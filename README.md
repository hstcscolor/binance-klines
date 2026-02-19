# Binance K线数据抓取工具

从 Binance 抓取现货和永续合约的 1 分钟 K 线数据，支持定时增量更新，存储到 SQLite 数据库。

## 安装

```bash
go build -o binance-klines
```

## 配置

编辑 `config.json`：

```json
{
  "symbols": ["BTCUSDT", "ETHUSDT", "SOLUSDT"],
  "database_path": "klines.db",
  "update_interval": 15,
  "spot": true,
  "futures": true
}
```

| 参数 | 说明 |
|------|------|
| `symbols` | 交易对列表 |
| `database_path` | 数据库路径 |
| `update_interval` | 更新间隔（分钟），0 表示只抓一次 |
| `spot` | 是否抓现货 |
| `futures` | 是否抓永续 |

## 运行

```bash
# 前台运行（Ctrl+C 退出）
./binance-klines

# 后台运行（Linux）
nohup ./binance-klines > klines.log 2>&1 &
```

## 工作流程

1. **首次启动**：从 2025-01-01 抓取到当前时间
2. **定时更新**：每隔 N 分钟增量抓取最新数据
3. **断点续传**：重启后自动从最后位置继续

## 数据表结构

```sql
-- 现货表
CREATE TABLE klines_spot (
    symbol TEXT NOT NULL,        -- 交易对
    interval TEXT NOT NULL,      -- 时间间隔
    open_time INTEGER NOT NULL,  -- 开盘时间戳(ms)
    close_time INTEGER,          -- 收盘时间戳(ms)
    open REAL,                   -- 开盘价
    high REAL,                   -- 最高价
    low REAL,                    -- 最低价
    close REAL,                  -- 收盘价
    volume REAL,                 -- 成交量
    quote_volume REAL,           -- 成交额
    trades INTEGER,              -- 成交笔数
    taker_buy_volume REAL,       -- 主动买入量
    taker_buy_quote REAL,        -- 主动买入额
    PRIMARY KEY (symbol, interval, open_time)
);

-- 永续表结构相同
CREATE TABLE klines_futures (...);
```

## 查询示例

```sql
-- 查询 BTCUSDT 某天的数据
SELECT * FROM klines_spot 
WHERE symbol='BTCUSDT' 
  AND open_time >= 1738368000000 
  AND open_time < 1738454400000
ORDER BY open_time;

-- 统计数据量
SELECT symbol, COUNT(*) FROM klines_spot GROUP BY symbol;
SELECT symbol, COUNT(*) FROM klines_futures GROUP BY symbol;
```

## Python 读取

```python
import sqlite3
import pandas as pd

conn = sqlite3.connect('klines.db')

df = pd.read_sql("""
    SELECT * FROM klines_spot 
    WHERE symbol='BTCUSDT'
    ORDER BY open_time
""", conn)

df['datetime'] = pd.to_datetime(df['open_time'], unit='ms')
df.set_index('datetime', inplace=True)
```

## 注意事项

1. Binance API 限制：1200 次/分钟，程序已内置 100ms 延迟
2. 现货每次最多 1000 条，永续每次最多 1500 条
3. 断点续传：由于使用 `INSERT OR REPLACE`，重复运行不会重复插入
