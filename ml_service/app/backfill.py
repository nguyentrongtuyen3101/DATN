"""
Bù dự đoán bị thiếu khi service / Docker ngừng hoặc nghẽn.

Bình thường mỗi nến 5 phút được dự đoán ngay khi đóng. Lúc hệ thống đứng, các nến đó không có dự đoán -> biểu đồ
mất chấm dự đoán. Bù lại một cách trung thực = làm đúng như lúc đó chạy bình thường:
- đặc trưng của nến cần dự đoán chỉ tính từ các nến tới hết nến đó (mọi đặc trưng chỉ nhìn về quá khứ);
- dùng mô hình ĐANG CHẠY lúc đó: phiên bản được đưa vào dùng (promoted) mới nhất có trained_at <= thời điểm dự đoán.
  Mô hình này học trên dữ liệu trước thời điểm đó nên không "nhìn thấy" giá cần đoán. Khoảng trống cũ hơn mọi phiên
  bản còn giữ thì bỏ qua - không bao giờ dùng mô hình mới hơn (đã học cả giá cần đoán, chấm sẽ đúng một cách giả tạo).

Nến bị coi là thiếu khi số mã có dự đoán < một nửa mức thường thấy (gồm cả lượt dự đoán chạy dở). Dự đoán bù ghi
cùng khoá (mã, mô hình, thời điểm) như lượt thường; phân biệt được nhờ created_at muộn hơn target_time.

    python -m app.backfill crypto                 # bù 7 ngày gần đây (BACKFILL_HOURS)
    python -m app.backfill all --hours 24 --dry-run
"""

import argparse
import logging
from datetime import datetime, timedelta, timezone

import numpy as np
import pandas as pd

from . import db
from .calendar import bar_index, bar_open_time, target_time
from .config import ASSETS, AssetConfig, Settings
from .features import fill_missing_bars, prepare, session_mask
from .model import ModelRegistry
from .predict import _history_window, build_predictions
from .train import CLOSE_GRACE

log = logging.getLogger(__name__)

# Nến gần đây hơn mốc này để lượt dự đoán thường lo (và chờ backend gộp xong nến khi đang xả hàng đợi)
SETTLE = timedelta(minutes=15)
# Nến có số mã được dự đoán dưới tỉ lệ này so với mức thường thấy -> coi là thiếu (lượt dự đoán chạy dở)
MIN_COVERAGE = 0.5


def _ts(value) -> pd.Timestamp:
    t = pd.Timestamp(value)
    return t.tz_localize("UTC") if t.tzinfo is None else t.tz_convert("UTC")


def live_models(metas: list[dict]) -> list[dict]:
    """Các phiên bản đã từng được dùng thật (promoted), sắp theo trained_at cũ -> mới."""
    live = [m for m in metas if m.get("promoted", True) and m.get("trained_at") and m.get("model_name")]
    return sorted(live, key=lambda m: _ts(m["trained_at"]))


def model_at(models: list[dict], when: pd.Timestamp) -> dict | None:
    """Mô hình đang chạy lúc `when`: bản promoted mới nhất có trained_at <= when (models: kết quả live_models)."""
    chosen = None
    for meta in models:
        if _ts(meta["trained_at"]) <= when:
            chosen = meta
        else:
            break
    return chosen


def decided_at(bars: np.ndarray, cfg: AssetConfig) -> pd.Series:
    """Thời điểm lượt dự đoán thường chạy cho từng nến: nến đóng + CLOSE_GRACE (nến đã được gộp xong)."""
    close = pd.Timedelta(minutes=cfg.tf_minutes) + CLOSE_GRACE
    return pd.Series([bar_open_time(int(b), cfg.calendar, cfg.tf_minutes) + close for b in bars], index=bars)


def find_missing_bars(bar_times: pd.Series, counts: dict[pd.Timestamp, int], cfg: AssetConfig) -> np.ndarray:
    """
    bar_times: thời điểm mở các nến thị trường có dữ liệu; counts: số mã có dự đoán theo target_time.
    -> số thứ tự các nến thiếu dự đoán (không có, hoặc ít hơn MIN_COVERAGE x mức trung vị của các nến có dự đoán).
    """
    if bar_times.empty:
        return np.array([], dtype="int64")
    bar_times = bar_times[session_mask(bar_times, cfg)]
    bars = np.unique(bar_index(bar_times, cfg.calendar, cfg.tf_minutes))
    # So theo số nano giây (UTC): Timestamp từ DB (micro giây) và từ lịch (nano giây) cùng thời điểm
    by_ns = {_ts(t).value: n for t, n in counts.items()}
    positive = [n for n in by_ns.values() if n > 0]
    threshold = max(1.0, MIN_COVERAGE * float(np.median(positive))) if positive else 1.0
    missing = [
        b for b in bars
        if by_ns.get(target_time(int(b), cfg.horizon, cfg.calendar, cfg.tf_minutes).value, 0) < threshold
    ]
    return np.array(missing, dtype="int64")


def backfill_asset(
    asset: str,
    settings: Settings,
    hours: int | None = None,
    dry_run: bool = False,
    skip: set[int] | None = None,
) -> list[dict]:
    """
    Bù dự đoán thiếu của 1 loại tài sản trong `hours` giờ gần đây. skip: số thứ tự nến đã thử mà không dự đoán được
    (thiếu dữ liệu khởi động đặc trưng sau khi collector đứt...) - không đọc lại nến cho chúng ở lượt sau; hàm tự thêm vào.
    """
    cfg = ASSETS[asset]
    registry = ModelRegistry(settings.models_dir)
    models = live_models(registry.versions(asset))
    if not models:
        return []

    now = datetime.now(timezone.utc)
    # Trước bản cũ nhất còn giữ thì không có mô hình trung thực để bù -> không tìm ở đó
    since = max(now - timedelta(hours=hours or settings.backfill_hours), _ts(models[0]["trained_at"]).to_pydatetime())
    until = now - CLOSE_GRACE - timedelta(minutes=cfg.tf_minutes)  # chỉ nến đã đóng

    with db.connect(settings.database_url) as conn:
        bars = find_missing_bars(
            db.load_bar_times(conn, asset, cfg.timeframe, since, until), db.prediction_counts(conn, asset, since), cfg
        )
        when = decided_at(bars, cfg)
        bars = np.array([b for b in bars if when[b] <= now - SETTLE and (skip is None or b not in skip)], dtype="int64")
        if len(bars) == 0:
            return []

        # Đọc nến từ trước nến thiếu đầu tiên đủ dài để khởi động đặc trưng (như lượt dự đoán thường)
        first_open = bar_open_time(int(bars.min()), cfg.calendar, cfg.tf_minutes).to_pydatetime()
        candles = db.load_candles(conn, asset, cfg.timeframe, first_open - _history_window(cfg.calendar, cfg.tf_minutes), until)
        candles = fill_missing_bars(candles, cfg)
        df = prepare(candles, cfg, with_target=False) if not candles.empty else candles
        if not df.empty:
            df = df[df["bar"].isin(bars)]
            if cfg.min_price > 0:
                df = df[df["close"] >= cfg.min_price]

        rows: list[dict] = []
        done: set[int] = set()
        no_model = 0
        # Nhóm theo mô hình đang chạy lúc đó: mỗi phiên bản nạp 1 lần
        by_version: dict[str, tuple[dict, list[int]]] = {}
        for b in bars:
            meta = model_at(models, when[b])
            if meta is None:
                no_model += 1
                continue
            by_version.setdefault(meta["version"], (meta, []))[1].append(int(b))
        for meta, version_bars in by_version.values():
            part = df[df["bar"].isin(version_bars)].dropna(subset=meta["features"]) if not df.empty else df
            if part.empty:
                continue
            model = registry.load_version(asset, meta)
            quantile = registry.load_quantile(asset, meta)
            rows += build_predictions(part, model, quantile, meta, cfg)
            done.update(int(b) for b in part["bar"].unique())

        if skip is not None:
            skip.update(int(b) for b in bars if int(b) not in done)
        if rows and not dry_run:
            db.upsert_predictions(conn, rows)

    log.info(
        "[%s] Backfill: %d nến thiếu dự đoán -> %s %d dự đoán (%d nến không có mô hình chạy lúc đó, mô hình: %s)",
        asset, len(bars), "đã tính" if dry_run else "đã ghi", len(rows), no_model,
        ", ".join(sorted({m["model_name"] for m, _ in by_version.values()})) or "-",
    )
    return rows


def main():
    parser = argparse.ArgumentParser(description="Bù dự đoán bị thiếu khi hệ thống ngừng / nghẽn")
    parser.add_argument("asset", choices=[*ASSETS, "all"])
    parser.add_argument("--hours", type=int, default=None, help="tìm trong chừng này giờ gần đây (mặc định BACKFILL_HOURS)")
    parser.add_argument("--dry-run", action="store_true", help="chỉ tính, không ghi DB")
    args = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")

    settings = Settings()
    for asset in ASSETS if args.asset == "all" else [args.asset]:
        backfill_asset(asset, settings, hours=args.hours, dry_run=args.dry_run)


if __name__ == "__main__":
    main()
