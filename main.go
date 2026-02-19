package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// 配置
type Config struct {
	Symbols      []string `json:"symbols"`       // 交易对列表
	DatabasePath string   `json:"database_path"` // 数据库路径
	UpdateInterval int    `json:"update_interval"` // 更新间隔（分钟）
	Spot         bool     `json:"spot"`          // 抓现货
	Futures      bool     `json:"futures"`       // 抓永续
}

var config Config

func main() {
	// 加载配置
	if err := loadConfig("config.json"); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 初始化数据库
	db, err := initDB(config.DatabasePath)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()

	// 首次抓取：从最早数据到现在
	fmt.Println("🚀 首次抓取...")
	for _, symbol := range config.Symbols {
		if config.Spot {
			fmt.Printf("\n📊 现货 %s\n", symbol)
			// 获取数据库中最新时间
			lastTs := getLastTimestamp(db, "spot", symbol)
			fetchAndSave(db, "spot", symbol, lastTs, time.Now().UnixMilli())
		}
		if config.Futures {
			fmt.Printf("\n📈 永续 %s\n", symbol)
			lastTs := getLastTimestamp(db, "futures", symbol)
			fetchAndSave(db, "futures", symbol, lastTs, time.Now().UnixMilli())
		}
	}

	// 定时更新
	if config.UpdateInterval > 0 {
		fmt.Printf("\n⏰ 每 %d 分钟更新一次，按 Ctrl+C 退出\n", config.UpdateInterval)
		ticker := time.NewTicker(time.Duration(config.UpdateInterval) * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			fmt.Printf("\n🔄 %s 更新数据...\n", time.Now().Format("2006-01-02 15:04:05"))
			for _, symbol := range config.Symbols {
				if config.Spot {
					lastTs := getLastTimestamp(db, "spot", symbol)
					fetchAndSave(db, "spot", symbol, lastTs, time.Now().UnixMilli())
				}
				if config.Futures {
					lastTs := getLastTimestamp(db, "futures", symbol)
					fetchAndSave(db, "futures", symbol, lastTs, time.Now().UnixMilli())
				}
			}
			fmt.Println("✓ 更新完成")
		}
	}
}

func loadConfig(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		// 创建默认配置
		config = Config{
			Symbols:        []string{"BTCUSDT", "ETHUSDT", "SOLUSDT"},
			DatabasePath:   "klines.db",
			UpdateInterval: 15,
			Spot:           true,
			Futures:        true,
		}
		return saveConfig(path)
	}
	return json.Unmarshal(data, &config)
}

func saveConfig(path string) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func initDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_synchronous=NORMAL")
	if err != nil {
		return nil, err
	}

	db.Exec("PRAGMA journal_mode = WAL")
	db.Exec("PRAGMA synchronous = NORMAL")

	// 现货表
	db.Exec(`
		CREATE TABLE IF NOT EXISTS klines_spot (
			symbol INTEGER NOT NULL,
			ts INTEGER NOT NULL,
			o INTEGER NOT NULL,
			h INTEGER NOT NULL,
			l INTEGER NOT NULL,
			c INTEGER NOT NULL,
			v INTEGER NOT NULL,
			qv INTEGER NOT NULL,
			tr INTEGER NOT NULL,
			tb_v INTEGER NOT NULL,
			tb_qv INTEGER NOT NULL,
			PRIMARY KEY (symbol, ts)
		) WITHOUT ROWID
	`)

	// 永续表
	db.Exec(`
		CREATE TABLE IF NOT EXISTS klines_futures (
			symbol INTEGER NOT NULL,
			ts INTEGER NOT NULL,
			o INTEGER NOT NULL,
			h INTEGER NOT NULL,
			l INTEGER NOT NULL,
			c INTEGER NOT NULL,
			v INTEGER NOT NULL,
			qv INTEGER NOT NULL,
			tr INTEGER NOT NULL,
			tb_v INTEGER NOT NULL,
			tb_qv INTEGER NOT NULL,
			PRIMARY KEY (symbol, ts)
		) WITHOUT ROWID
	`)

	return db, nil
}

// 获取最后时间戳
func getLastTimestamp(db *sql.DB, marketType, symbol string) int64 {
	table := "klines_spot"
	if marketType == "futures" {
		table = "klines_futures"
	}

	symbolID := getSymbolID(symbol)
	var ts int64
	err := db.QueryRow(fmt.Sprintf("SELECT MAX(ts) FROM %s WHERE symbol = ?", table), symbolID).Scan(&ts)
	if err != nil || ts == 0 {
		// 没有数据，从 2025-01-01 开始
		return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	}
	// 返回最后时间的下一分钟
	return (ts + 60) * 1000
}

var symbolMap = map[string]int{
	"BTCUSDT": 1, "ETHUSDT": 2, "BNBUSDT": 3, "SOLUSDT": 4,
	"XRPUSDT": 5, "DOGEUSDT": 6, "ADAUSDT": 7, "AVAXUSDT": 8,
	"DOTUSDT": 9, "LINKUSDT": 10, "MATICUSDT": 11, "LTCUSDT": 12,
}

func getSymbolID(symbol string) int {
	if id, ok := symbolMap[strings.ToUpper(symbol)]; ok {
		return id
	}
	id := len(symbolMap) + 1
	symbolMap[strings.ToUpper(symbol)] = id
	return id
}

const priceScale = 100000000

func fetchAndSave(db *sql.DB, marketType, symbol string, startMs, endMs int64) error {
	client := &http.Client{Timeout: 10 * time.Second}

	var baseURL string
	var limit int
	var tableName string

	if marketType == "spot" {
		baseURL = "https://api.binance.com/api/v3/klines"
		limit = 1000
		tableName = "klines_spot"
	} else {
		baseURL = "https://fapi.binance.com/fapi/v1/klines"
		limit = 1500
		tableName = "klines_futures"
	}

	symbolID := getSymbolID(symbol)
	current := startMs
	total := 0

	for current < endMs {
		params := url.Values{}
		params.Set("symbol", symbol)
		params.Set("interval", "1m")
		params.Set("startTime", strconv.FormatInt(current, 10))
		params.Set("endTime", strconv.FormatInt(endMs, 10))
		params.Set("limit", strconv.Itoa(limit))

		resp, err := client.Get(baseURL + "?" + params.Encode())
		if err != nil {
			fmt.Printf("  ❌ 请求失败: %v\n", err)
			return err
		}

		var raw [][]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			resp.Body.Close()
			return err
		}
		resp.Body.Close()

		if len(raw) == 0 {
			break
		}

		count, _ := insertKlines(db, tableName, symbolID, raw)
		total += count
		lastTime := int64(raw[len(raw)-1][0].(float64))
		current = lastTime + 60000
		time.Sleep(100 * time.Millisecond)
	}

	if total > 0 {
		fmt.Printf("  ✓ %s 新增 %d 条\n", symbol, total)
	}
	return nil
}

func insertKlines(db *sql.DB, tableName string, symbolID int, data [][]interface{}) (int, error) {
	tx, _ := db.Begin()
	defer tx.Rollback()

	query := fmt.Sprintf(`
		INSERT OR REPLACE INTO %s 
		(symbol, ts, o, h, l, c, v, qv, tr, tb_v, tb_qv)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, tableName)

	stmt, _ := tx.Prepare(query)
	defer stmt.Close()

	count := 0
	for _, k := range data {
		stmt.Exec(
			symbolID,
			toInt64(k[0])/1000,
			int64(toFloat64(k[1])*priceScale),
			int64(toFloat64(k[2])*priceScale),
			int64(toFloat64(k[3])*priceScale),
			int64(toFloat64(k[4])*priceScale),
			int64(toFloat64(k[5])*1e8),
			int64(toFloat64(k[7])*1e8),
			toInt(k[8]),
			int64(toFloat64(k[9])*1e8),
			int64(toFloat64(k[10])*1e8),
		)
		count++
	}
	tx.Commit()
	return count, nil
}

func toFloat64(v interface{}) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	default:
		return 0
	}
}

func toInt64(v interface{}) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		i, _ := strconv.ParseInt(t, 10, 64)
		return i
	default:
		return 0
	}
}

func toInt(v interface{}) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case string:
		i, _ := strconv.Atoi(t)
		return i
	default:
		return 0
	}
}
