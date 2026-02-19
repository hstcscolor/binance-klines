# 数据格式说明

## 优化后的表结构

```sql
CREATE TABLE klines_spot (
    symbol INTEGER NOT NULL,  -- 交易对ID（见 symbolMap）
    ts INTEGER NOT NULL,      -- 时间戳（秒）
    o INTEGER NOT NULL,       -- 开盘价 × 10^8
    h INTEGER NOT NULL,       -- 最高价 × 10^8
    l INTEGER NOT NULL,       -- 最低价 × 10^8
    c INTEGER NOT NULL,       -- 收盘价 × 10^8
    v INTEGER NOT NULL,       -- 成交量 × 10^8
    qv INTEGER NOT NULL,      -- 成交额 × 10^8
    tr INTEGER NOT NULL,      -- 成交笔数
    tb_v INTEGER NOT NULL,    -- 主动买入量 × 10^8
    tb_qv INTEGER NOT NULL,   -- 主动买入额 × 10^8
    PRIMARY KEY (symbol, ts)
) WITHOUT ROWID;
```

## 交易对 ID 映射

```
BTCUSDT=1, ETHUSDT=2, BNBUSDT=3, SOLUSDT=4, XRPUSDT=5,
DOGEUSDT=6, ADAUSDT=7, AVAXUSDT=8, DOTUSDT=9, LINKUSDT=10
```

## 查询示例

```sql
-- 查询 BTCUSDT (symbol=1) 2025-01-01 的数据
SELECT 
    datetime(ts, 'unixepoch') as time,
    o / 100000000.0 as open,
    h / 100000000.0 as high,
    l / 100000000.0 as low,
    c / 100000000.0 as close,
    v / 100000000.0 as volume
FROM klines_spot 
WHERE symbol = 1 
  AND ts >= 1735689600 
ORDER BY ts;

-- 统计
SELECT 
    symbol,
    COUNT(*) as records,
    MIN(datetime(ts, 'unixepoch')) as start_time,
    MAX(datetime(ts, 'unixepoch')) as end_time
FROM klines_spot 
GROUP BY symbol;
```

## Python 读取

```python
import sqlite3
import pandas as pd

conn = sqlite3.connect('klines.db')

df = pd.read_sql("""
    SELECT 
        ts,
        o / 1e8 as open,
        h / 1e8 as high,
        l / 1e8 as low,
        c / 1e8 as close,
        v / 1e8 as volume
    FROM klines_spot
    WHERE symbol = 1
    ORDER BY ts
""", conn)

df['datetime'] = pd.to_datetime(df['ts'], unit='s')
df.set_index('datetime', inplace=True)
```

## 存储效率

- 1 天数据：~100 KB
- 1 年（单交易对）：~90 MB
- 10 个主流交易对：~900 MB

优化措施：
1. WITHOUT ROWID 节省主键存储
2. 交易对用整数 ID
3. 时间戳用秒级
4. 价格/数量乘以精度存整数
