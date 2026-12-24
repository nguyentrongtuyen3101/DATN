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
import math
from dataclasses import asdict
from datetime import datetime, timedelta, timezone

from . import db
from .calendar import vn_slots
from .config import ASSETS, AssetConfig, Settings
from .features import feature_columns, fill_missing_bars, filter_symbols, prepare, training_rows
from .model import (
    QUANTILES,
    ModelRegistry,
    compare_with_current,
    fit_final,
    fit_quantile,
    summarize,
    walk_forward,
)

log = logging.getLogger(__name__)

# Nến vừa đóng có thể chưa được backend gộp xong (cron gộp mỗi 30 giây) -> chỉ dùng nến đóng trước mốc này
CLOSE_GRACE = timedelta(seconds=90)


class NotEnoughData(Exception):
    pass


def compare_min_bars(cfg: AssetConfig) -> int:
    """Số nến tối thiểu để so mô hình mới / cũ trên cùng dữ liệu: nửa ngày giao dịch (crypto 144, chứng khoán 26)."""
    per_day = vn_slots(cfg.tf_minutes)[1] if cfg.calendar == "vn" else 24 * 60 // cfg.tf_minutes
    return per_day // 2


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
    candles = fill_missing_bars(candles, cfg)
    log.info("[%s] %d nến, %d/%d mã sau khi lọc thanh khoản", asset, len(candles), candles["symbol_id"].nunique(), raw_symbols)

    data = training_rows(prepare(candles, cfg), cfg)
    if len(data) < settings.min_train_rows:
        raise NotEnoughData(
            f"[{asset}] chỉ có {len(data)} mẫu train (cần >= {settings.min_train_rows}) - chờ tích luỹ thêm dữ liệu"
        )

    log.info("[%s] Walk-forward trên %d mẫu, %d mã ...", asset, len(data), data["symbol_id"].nunique())
    folds, best_iterations, fold_model = walk_forward(data, features, cfg.horizon, n_jobs=settings.xgb_n_jobs)
    metrics = summarize(folds)
    if not folds:
        raise NotEnoughData(f"[{asset}] dữ liệu quá ngắn để chia lượt walk-forward")

    registry = ModelRegistry(settings.models_dir)
    comparison = compare_with_current(registry, asset, data, folds, fold_model, features, compare_min_bars(cfg))
    if comparison is not None:
        log.info(
            "[%s] So với bản đang dùng trên %d dòng / %d nến mới (%s -> %s): skill mới %.4f / cũ %.4f, đúng chiều %.3f / %.3f",
            asset, comparison["rows"], comparison["bars"], comparison["from"], comparison["to"],
            comparison["new"]["skill"], comparison["old"]["skill"],
            comparison["new"]["dir_acc"], comparison["old"]["dir_acc"],
        )

    log.info("[%s] Train mô hình cuối trên toàn bộ dữ liệu ...", asset)
    model, n_estimators = fit_final(data, features, best_iterations, settings.xgb_n_jobs)
    quantile_model = fit_quantile(data[features], data["target"], settings.xgb_n_jobs, n_estimators)
    importance = dict(sorted(zip(features, map(float, model.feature_importances_)), key=lambda kv: -kv[1]))

    meta = registry.save(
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
                # Số ngày THỰC SỰ có dữ liệu (from -> to có thể chứa quãng collector tắt: 18/10 - 30/11/2026)
                "days": int(data["open_time"].dt.normalize().nunique()),
                "lookback_days": days or settings.lookback_days,
            },
            "metrics": metrics,
            "folds": folds,
            "beats_naive": bool(metrics.get("skill", 0) > 0),
            "feature_importance": importance,
            "quantiles": list(QUANTILES),
        },
        force=force,
        quantile_model=quantile_model,
        comparison=comparison,
    )
    return meta


def _json_safe(value):
    """NaN / inf không hợp lệ trong JSON của Postgres -> None."""
    if isinstance(value, float) and not math.isfinite(value):
        return None
    if isinstance(value, dict):
        return {k: _json_safe(v) for k, v in value.items()}
    if isinstance(value, list):
        return [_json_safe(v) for v in value]
    return value


def train_and_record(asset: str, settings: Settings, force: bool = False, days: int | None = None) -> dict | None:
    """
    train_asset + ghi kết quả vào lịch sử train (model_training_runs) cho trang quản trị.
    Trả về meta khi train xong (dù có thay mô hình đang dùng hay không), None khi thiếu dữ liệu.
    Lỗi khác vẫn ném ra sau khi đã ghi lịch sử. Không ghi được lịch sử thì chỉ log, không làm hỏng lần train.
    """
    started = datetime.now(timezone.utc)
    run = {"asset": asset, "started_at": started, "model_name": None, "metrics": None, "data": None, "message": None}
    try:
        meta = train_asset(asset, settings, force=force, days=days)
        top = dict(list(meta["feature_importance"].items())[:8])
        run.update(
            status="promoted" if meta["promoted"] else "kept_old",
            model_name=meta["model_name"],
            metrics=_json_safe({**meta["metrics"], "folds_detail": [
                {k: f.get(k) for k in ("fold", "dir_acc", "skill", "coverage", "n")} for f in meta["folds"]
            ]}),
            data=_json_safe({**meta["data"], "feature_importance": top}),
        )
        return meta
    except NotEnoughData as e:
        run.update(status="not_enough_data", message=str(e))
        log.warning("%s", e)
        return None
    except Exception as e:
        run.update(status="failed", message=f"{type(e).__name__}: {e}"[:2000])
        raise
    finally:
        try:
            with db.connect(settings.database_url) as conn:
                db.insert_training_run(conn, run)
        except Exception:  # noqa: BLE001 - lịch sử chỉ để theo dõi
            log.exception("[%s] Không ghi được lịch sử train", asset)


def print_report(meta: dict):
    m = meta["metrics"]
    print(f"\n=== {meta['asset'].upper()} - {meta['model_name']} ({'ĐANG DÙNG' if meta['promoted'] else 'không thay bản cũ'})")
    print(f"Dữ liệu : {meta['data']['rows']} mẫu, {meta['data']['symbols']} mã, {meta['data']['from']} -> {meta['data']['to']}")
    print(f"Dự đoán : log-return sau {meta['config']['horizon']} nến {meta['config']['timeframe']}")
    print(f"Walk-forward ({m['folds']} lượt, {m['n']} mẫu kiểm tra):")
    print(f"  Đúng chiều tăng/giảm (dir_acc) : {m['dir_acc']:.3f}   (0.5 = đoán bừa)")
    if m.get("dir_baseline") is not None and math.isfinite(m["dir_baseline"]):
        print(f"  Luôn đoán theo chiều lúc train : {m['dir_baseline']:.3f}   (dir_acc phải hơn cả mức này)")
    print(f"  Skill so với 'giá không đổi'   : {m['skill']:+.4f}  (> 0 là tốt hơn)")
    print(f"  MAE {m['mae']:.5f} | MAE naive {m['mae_naive']:.5f} | RMSE {m['rmse']:.5f} | corr {m['corr']:.3f}")
    if "coverage" in m:
        print(f"  Khoảng dự đoán 80%             : giá thật nằm trong {m['coverage']:.1%}, rộng TB {m['interval_width']:.4f}")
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
        meta = train_and_record(asset, settings, force=args.force, days=args.days)
        if meta is None:
            continue
        print_report(meta)
        if args.json:
            print(json.dumps(meta, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
