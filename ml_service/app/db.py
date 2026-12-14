"""Đọc nến / ghi dự đoán vào Postgres của backend_core."""

import uuid
from datetime import datetime

import pandas as pd
import psycopg
from psycopg.types.json import Jsonb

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
INSERT INTO predictions (id, symbol_id, model_name, target_time, predicted_price, confidence,
                         base_price, lower_price, upper_price, explanation)
VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
ON CONFLICT (symbol_id, model_name, target_time) DO UPDATE SET
    predicted_price = EXCLUDED.predicted_price,
    confidence = EXCLUDED.confidence,
    base_price = EXCLUDED.base_price,
    lower_price = EXCLUDED.lower_price,
    upper_price = EXCLUDED.upper_price,
    explanation = EXCLUDED.explanation,
    created_at = now()
"""

BAR_TIMES_SQL = """
SELECT DISTINCT c.open_time
FROM candles c
JOIN symbols s ON s.id = c.symbol_id
WHERE s.asset_type = %(asset)s AND s.is_active AND s.is_tracked
  AND c.timeframe = %(timeframe)s
  AND c.open_time >= %(since)s AND c.open_time < %(until)s
"""

PREDICTION_COUNTS_SQL = """
SELECT p.target_time, count(DISTINCT p.symbol_id)
FROM predictions p
JOIN symbols s ON s.id = p.symbol_id
WHERE s.asset_type = %(asset)s AND p.target_time >= %(since)s
GROUP BY p.target_time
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


def load_bar_times(conn: psycopg.Connection, asset: str, timeframe: str, since: datetime, until: datetime) -> pd.Series:
    """Các thời điểm mở nến mà thị trường (ít nhất 1 mã của loại tài sản) có dữ liệu, trong [since, until)."""
    with conn.cursor() as cur:
        cur.execute(BAR_TIMES_SQL, {"asset": asset, "timeframe": timeframe, "since": since, "until": until})
        rows = cur.fetchall()
    return pd.Series(pd.to_datetime([r[0] for r in rows], utc=True), dtype="datetime64[ns, UTC]")


def prediction_counts(conn: psycopg.Connection, asset: str, since: datetime) -> dict[pd.Timestamp, int]:
    """Số mã có dự đoán ở từng thời điểm dự đoán (target_time >= since) của 1 loại tài sản."""
    with conn.cursor() as cur:
        cur.execute(PREDICTION_COUNTS_SQL, {"asset": asset, "since": since})
        return {pd.Timestamp(t).tz_convert("UTC"): int(n) for t, n in cur.fetchall()}


def upsert_predictions(conn: psycopg.Connection, rows: list[dict]) -> int:
    """Ghi dự đoán; chạy lại cùng mô hình + cùng thời điểm dự đoán thì cập nhật dòng cũ (không sinh trùng)."""
    if not rows:
        return 0
    params = [
        (
            str(uuid.uuid4()), r["symbol_id"], r["model_name"], r["target_time"], r["predicted_price"],
            r["confidence"], r["base_price"], r["lower_price"], r["upper_price"], Jsonb(r["explanation"]),
        )
        for r in rows
    ]
    with conn.cursor() as cur:
        cur.executemany(UPSERT_PREDICTION_SQL, params)
    return len(params)


INSERT_TRAINING_RUN_SQL = """
INSERT INTO model_training_runs (asset, status, model_name, started_at, metrics, data, message)
VALUES (%(asset)s, %(status)s, %(model_name)s, %(started_at)s, %(metrics)s, %(data)s, %(message)s)
"""


def insert_training_run(conn: psycopg.Connection, run: dict) -> None:
    """Ghi 1 lần train vào lịch sử (status: promoted / kept_old / not_enough_data / failed)."""
    with conn.cursor() as cur:
        cur.execute(
            INSERT_TRAINING_RUN_SQL,
            {
                **run,
                "metrics": Jsonb(run["metrics"]) if run.get("metrics") is not None else None,
                "data": Jsonb(run["data"]) if run.get("data") is not None else None,
            },
        )
