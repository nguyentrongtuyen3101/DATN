"""Đọc nến / ghi dự đoán vào Postgres của backend_core."""

import uuid
from datetime import datetime

import pandas as pd
import psycopg

CANDLES_SQL = """
SELECT c.symbol_id, s.ticker, c.open_time,
       c.open_price::float8 AS open, c.high_price::float8 AS high,
       c.low_price::float8 AS low, c.close_price::float8 AS close,
       COALESCE(c.volume, 0)::float8 AS volume
FROM candles c
JOIN symbols s ON s.id = c.symbol_id
WHERE s.asset_type = %(asset)s AND s.is_active AND s.is_tracked
  AND c.timeframe = %(timeframe)s
  AND c.open_time >= %(since)s AND c.open_time < %(until)s
ORDER BY c.symbol_id, c.open_time
"""

UPSERT_PREDICTION_SQL = """
INSERT INTO predictions (id, symbol_id, model_name, target_time, predicted_price, confidence)
VALUES (%s, %s, %s, %s, %s, %s)
ON CONFLICT (symbol_id, model_name, target_time) DO UPDATE SET
    predicted_price = EXCLUDED.predicted_price,
    confidence = EXCLUDED.confidence,
    created_at = now()
"""

CANDLE_COLUMNS = ["symbol_id", "ticker", "open_time", "open", "high", "low", "close", "volume"]


def connect(database_url: str) -> psycopg.Connection:
    return psycopg.connect(database_url, autocommit=True)


def load_candles(
    conn: psycopg.Connection, asset: str, timeframe: str, since: datetime, until: datetime
) -> pd.DataFrame:
    """
    Nến của các mã đang hoạt động + có lấy giá (is_tracked), open_time trong [since, until).
    Gọi với until = thời điểm cắt - độ dài nến để chỉ lấy nến ĐÃ ĐÓNG (nến đang chạy có số liệu dở dang).
    """
    with conn.cursor() as cur:
        cur.execute(CANDLES_SQL, {"asset": asset, "timeframe": timeframe, "since": since, "until": until})
        rows = cur.fetchall()
    df = pd.DataFrame(rows, columns=CANDLE_COLUMNS)
    df["open_time"] = pd.to_datetime(df["open_time"], utc=True)
    return df


def upsert_predictions(conn: psycopg.Connection, rows: list[dict]) -> int:
    """Ghi dự đoán; chạy lại cùng mô hình + cùng thời điểm dự đoán thì cập nhật dòng cũ (không sinh trùng)."""
    if not rows:
        return 0
    params = [
        (str(uuid.uuid4()), r["symbol_id"], r["model_name"], r["target_time"], r["predicted_price"], r["confidence"])
        for r in rows
    ]
    with conn.cursor() as cur:
        cur.executemany(UPSERT_PREDICTION_SQL, params)
    return len(params)
