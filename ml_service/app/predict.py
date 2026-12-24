"""
Dự đoán bằng mô hình đang dùng rồi ghi vào bảng predictions.

    python -m app.predict crypto             # dự đoán + ghi DB
    python -m app.predict all --dry-run      # chỉ in, không ghi
"""

import argparse
import logging
import math
from datetime import datetime, timedelta, timezone

import numpy as np
import pandas as pd

from . import db
from .calendar import bar_index, local_minute_of_day, target_time
from .config import ASSETS, AssetConfig, Settings
from .explain import explain
from .features import HISTORY_BARS, fill_missing_bars, prepare
from .model import ModelRegistry
from .train import CLOSE_GRACE

log = logging.getLogger(__name__)

# Chặn dự đoán phi lý (± 20% trong 1 giờ / 30 phút) nếu mô hình gặp dữ liệu lạ
MAX_ABS_RETURN = 0.2


def _history_window(calendar: str, tf_minutes: int) -> timedelta:
    """Khoảng nến gần đây cần đọc để đủ HISTORY_BARS (+ dự phòng) cho mọi mã."""
    bars_needed = (HISTORY_BARS + 40) * tf_minutes
    if calendar == "24/7":
        return timedelta(minutes=bars_needed)
    # Chứng khoán: 1 ngày chỉ có ~52 nến 5 phút, cộng thêm cuối tuần / ngày lễ
    return timedelta(days=7)


def build_predictions(latest: pd.DataFrame, model, quantile, meta: dict, cfg: AssetConfig) -> list[dict]:
    """
    Dòng đặc trưng (mỗi dòng = 1 mã tại 1 nến, đã có cột bar / close / open_time) -> bản ghi dự đoán của mô hình meta.
    Dùng chung cho dự đoán thường (nến mới nhất) và backfill (nến bị bỏ lỡ lúc hệ thống ngừng).
    """
    if latest.empty:
        return []
    X = latest[meta["features"]]
    returns = np.clip(model.predict(X), -MAX_ABS_RETURN, MAX_ABS_RETURN)
    # Khoảng dự đoán 80% (mô hình phân vị); luôn bao lấy dự đoán chính
    if quantile is not None:
        bounds = np.clip(np.sort(quantile.predict(X), axis=1), -MAX_ABS_RETURN, MAX_ABS_RETURN)
        lows, highs = np.minimum(bounds[:, 0], returns), np.maximum(bounds[:, 1], returns)
    else:
        lows = highs = [None] * len(returns)
    reasons = explain(model, X, local_minute_of_day(latest["open_time"]))
    confidence = meta["metrics"].get("dir_acc")
    confidence = None if confidence is None or math.isnan(confidence) else round(float(confidence), 4)
    return [
        {
            "symbol_id": row.symbol_id,
            "ticker": row.ticker,
            "model_name": meta["model_name"],
            "target_time": target_time(int(row.bar), cfg.horizon, cfg.calendar, cfg.tf_minutes).to_pydatetime(),
            "base_price": float(row.close),
            "predicted_price": float(row.close * math.exp(ret)),
            "predicted_return": float(ret),
            "lower_price": None if lo is None else float(row.close * math.exp(lo)),
            "upper_price": None if hi is None else float(row.close * math.exp(hi)),
            "confidence": confidence,
            "explanation": why,
        }
        for row, ret, lo, hi, why in zip(latest.itertuples(index=False), returns, lows, highs, reasons)
    ]


def predict_asset(asset: str, settings: Settings, dry_run: bool = False) -> list[dict]:
    registry = ModelRegistry(settings.models_dir)
    loaded = registry.load_current(asset)
    if loaded is None:
        log.warning("[%s] Chưa có mô hình, bỏ qua dự đoán (chạy: python -m app.train %s)", asset, asset)
        return []
    model, meta = loaded
    quantile = registry.load_quantile(asset, meta)
    cfg = ASSETS[asset]
    features = meta["features"]  # đúng bộ đặc trưng lúc train

    now = datetime.now(timezone.utc)
    until = now - CLOSE_GRACE - timedelta(minutes=cfg.tf_minutes)
    with db.connect(settings.database_url) as conn:
        candles = db.load_candles(conn, asset, cfg.timeframe, now - _history_window(cfg.calendar, cfg.tf_minutes), until)
        if candles.empty:
            log.info("[%s] Không có nến gần đây", asset)
            return []

        candles = fill_missing_bars(candles, cfg)
        if candles.empty:
            log.info("[%s] Không có nến trong giờ giao dịch gần đây", asset)
            return []

        df = prepare(candles, cfg, with_target=False)
        latest = df.groupby("symbol_id", sort=False).tail(1).dropna(subset=features)
        # Nến cuối phải còn mới: mã ngừng giao dịch / collector đứt thì không dự đoán từ dữ liệu cũ
        now_bar = int(bar_index(pd.Series([until]), cfg.calendar, cfg.tf_minutes)[0])
        latest = latest[now_bar - latest["bar"] <= cfg.max_stale_bars]
        if cfg.min_price > 0:
            latest = latest[latest["close"] >= cfg.min_price]
        if latest.empty:
            log.info("[%s] Không mã nào có đủ nến mới để dự đoán", asset)
            return []

        rows = build_predictions(latest, model, quantile, meta, cfg)
        if not dry_run:
            db.upsert_predictions(conn, rows)

    log.info("[%s] %s %d dự đoán (mô hình %s)", asset, "Đã tính" if dry_run else "Đã ghi", len(rows), meta["model_name"])
    return rows


def main():
    parser = argparse.ArgumentParser(description="Dự đoán giá bằng mô hình đang dùng")
    parser.add_argument("asset", choices=[*ASSETS, "all"])
    parser.add_argument("--dry-run", action="store_true", help="chỉ in kết quả, không ghi DB")
    parser.add_argument("--top", type=int, default=10, help="số dòng in ra mỗi loại")
    args = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")

    settings = Settings()
    for asset in ASSETS if args.asset == "all" else [args.asset]:
        rows = predict_asset(asset, settings, dry_run=args.dry_run)
        for r in sorted(rows, key=lambda r: -abs(r["predicted_return"]))[: args.top]:
            print(
                f"  {r['ticker']:<12} {r['base_price']:>14,.4f} -> {r['predicted_price']:>14,.4f}"
                f"  ({r['predicted_return'] * 100:+.2f}%)  lúc {r['target_time']:%Y-%m-%d %H:%M} UTC"
            )


if __name__ == "__main__":
    main()
