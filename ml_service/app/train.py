"""
Train mô hình cho 1 / mọi loại tài sản.

    python -m app.train crypto            # train crypto
    python -m app.train all               # cả 3 loại
    python -m app.train stock --force     # thay mô hình đang dùng kể cả khi kém hơn
    python -m app.train crypto --days 30  # chỉ dùng 30 ngày gần nhất

Kết quả: models/<loại>/<phiên bản>/meta.json (chỉ số walk-forward, dữ liệu dùng, cấu hình).
"""

import argparse
import json
import logging
from dataclasses import asdict
from datetime import datetime, timedelta, timezone

from . import db
from .config import ASSETS, Settings
from .features import feature_columns, filter_symbols, prepare, training_rows
from .model import ModelRegistry, fit_final, summarize, walk_forward

log = logging.getLogger(__name__)

# Nến vừa đóng có thể chưa được backend gộp xong (cron gộp mỗi 30 giây) -> chỉ dùng nến đóng trước mốc này
CLOSE_GRACE = timedelta(seconds=90)


class NotEnoughData(Exception):
    pass


def train_asset(asset: str, settings: Settings, force: bool = False, days: int | None = None) -> dict:
    cfg = ASSETS[asset]
    features = feature_columns(cfg)
    now = datetime.now(timezone.utc)
    since = now - timedelta(days=days or settings.lookback_days)
    until = now - CLOSE_GRACE - timedelta(minutes=cfg.tf_minutes)

    log.info("[%s] Đọc nến %s từ %s ...", asset, cfg.timeframe, since.isoformat(timespec="minutes"))
    with db.connect(settings.database_url) as conn:
        candles = db.load_candles(conn, asset, cfg.timeframe, since, until)
    raw_symbols = candles["symbol_id"].nunique()
    candles = filter_symbols(candles, cfg)
    log.info("[%s] %d nến, %d/%d mã sau khi lọc thanh khoản", asset, len(candles), candles["symbol_id"].nunique(), raw_symbols)

    data = training_rows(prepare(candles, cfg), cfg)
    if len(data) < settings.min_train_rows:
        raise NotEnoughData(
            f"[{asset}] chỉ có {len(data)} mẫu train (cần >= {settings.min_train_rows}) - chờ tích luỹ thêm dữ liệu"
        )

    log.info("[%s] Walk-forward trên %d mẫu, %d mã ...", asset, len(data), data["symbol_id"].nunique())
    folds, best_iterations = walk_forward(data, features, cfg.horizon, n_jobs=settings.xgb_n_jobs)
    metrics = summarize(folds)
    if not folds:
        raise NotEnoughData(f"[{asset}] dữ liệu quá ngắn để chia lượt walk-forward")

    log.info("[%s] Train mô hình cuối trên toàn bộ dữ liệu ...", asset)
    model, n_estimators = fit_final(data, features, best_iterations, settings.xgb_n_jobs)
    importance = dict(sorted(zip(features, map(float, model.feature_importances_)), key=lambda kv: -kv[1]))

    meta = ModelRegistry(settings.models_dir).save(
        asset,
        model,
        {
            "asset": asset,
            "algorithm": "xgboost",
            "trained_at": now.isoformat(timespec="seconds"),
            "config": asdict(cfg),
            "features": features,
            "n_estimators": n_estimators,
            "data": {
                "rows": int(len(data)),
                "symbols": int(data["symbol_id"].nunique()),
                "from": str(data["open_time"].min()),
                "to": str(data["open_time"].max()),
                "lookback_days": days or settings.lookback_days,
            },
            "metrics": metrics,
            "folds": folds,
            "beats_naive": bool(metrics.get("skill", 0) > 0),
            "feature_importance": importance,
        },
        force=force,
    )
    return meta


def print_report(meta: dict):
    m = meta["metrics"]
    print(f"\n=== {meta['asset'].upper()} - {meta['model_name']} ({'ĐANG DÙNG' if meta['promoted'] else 'không thay bản cũ'})")
    print(f"Dữ liệu : {meta['data']['rows']} mẫu, {meta['data']['symbols']} mã, {meta['data']['from']} -> {meta['data']['to']}")
    print(f"Dự đoán : log-return sau {meta['config']['horizon']} nến {meta['config']['timeframe']}")
    print(f"Walk-forward ({m['folds']} lượt, {m['n']} mẫu kiểm tra):")
    print(f"  Đúng chiều tăng/giảm (dir_acc) : {m['dir_acc']:.3f}   (0.5 = đoán bừa)")
    print(f"  Skill so với 'giá không đổi'   : {m['skill']:+.4f}  (> 0 là tốt hơn)")
    print(f"  MAE {m['mae']:.5f} | MAE naive {m['mae_naive']:.5f} | RMSE {m['rmse']:.5f} | corr {m['corr']:.3f}")
    top = list(meta["feature_importance"].items())[:5]
    print("  Đặc trưng quan trọng nhất      : " + ", ".join(f"{k} {v:.2f}" for k, v in top))


def main():
    parser = argparse.ArgumentParser(description="Train mô hình dự đoán giá")
    parser.add_argument("asset", choices=[*ASSETS, "all"])
    parser.add_argument("--force", action="store_true", help="thay mô hình đang dùng kể cả khi kém hơn")
    parser.add_argument("--days", type=int, default=None, help="số ngày dữ liệu (mặc định LOOKBACK_DAYS)")
    parser.add_argument("--json", action="store_true", help="in toàn bộ meta dạng JSON")
    args = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")

    settings = Settings()
    for asset in ASSETS if args.asset == "all" else [args.asset]:
        try:
            meta = train_asset(asset, settings, force=args.force, days=args.days)
        except NotEnoughData as e:
            log.warning("%s", e)
            continue
        print_report(meta)
        if args.json:
            print(json.dumps(meta, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
