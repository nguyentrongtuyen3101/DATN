import json
from contextlib import contextmanager

import numpy as np
import pandas as pd
import pytest

from app import backfill
from app.backfill import backfill_asset, find_missing_bars, live_models, model_at
from app.calendar import bar_index, bar_open_time, target_time
from app.config import ASSETS, Settings
from app.features import feature_columns, fill_missing_bars, prepare, training_rows
from app.model import ModelRegistry, fit_final
from app.predict import _history_window, build_predictions
from tests.conftest import make_candles

CRYPTO = ASSETS["crypto"]
STOCK = ASSETS["stock"]


def _meta(version, trained_at, promoted=True):
    return {"version": version, "model_name": f"xgb-crypto-{version}", "trained_at": trained_at, "promoted": promoted}


def test_model_at_uses_model_live_at_that_time():
    models = live_models([
        _meta("v2", "2026-12-13T19:00:00+00:00"),
        _meta("v1", "2026-12-12T19:00:00+00:00"),
        _meta("bad", "2026-12-13T07:00:00+00:00", promoted=False),  # không được dùng thật -> bỏ qua
    ])
    assert [m["version"] for m in models] == ["v1", "v2"]
    assert model_at(models, pd.Timestamp("2026-12-13T08:00", tz="UTC"))["version"] == "v1"
    assert model_at(models, pd.Timestamp("2026-12-13T19:00", tz="UTC"))["version"] == "v2"
    # trước bản cũ nhất: không có mô hình trung thực -> không bù (không dùng bản mới hơn)
    assert model_at(models, pd.Timestamp("2026-12-12T18:59", tz="UTC")) is None


def _counts(bars, cfg, n):
    return {target_time(int(b), cfg.horizon, cfg.calendar, cfg.tf_minutes): n for b in bars}


def test_missing_bars_include_gaps_and_partial_runs():
    times = pd.Series(pd.date_range("2026-12-13 00:00", periods=20, freq="5min", tz="UTC"))
    bars = bar_index(times, CRYPTO.calendar, CRYPTO.tf_minutes)
    counts = _counts(bars[:10], CRYPTO, 400)  # 10 nến đầu đủ
    counts.update(_counts(bars[10:12], CRYPTO, 150))  # lượt chạy dở: < 50% mức thường thấy
    counts.update(_counts(bars[12:14], CRYPTO, 380))  # thiếu vài mã (bình thường) -> không bù
    # Timestamp từ DB là micro giây - vẫn phải khớp với thời điểm tính từ lịch (nano giây)
    counts = {pd.Timestamp(t.to_pydatetime()): n for t, n in counts.items()}
    assert list(find_missing_bars(times, counts, CRYPTO)) == list(bars[10:12]) + list(bars[14:])


def test_missing_bars_ignore_off_session_stock_candles():
    # UPCoM khớp tới 15:00 nhưng lịch dự đoán dừng ở nến ATC 14:45 -> nến 14:50, 14:55 không bị coi là thiếu
    times = pd.Series(pd.to_datetime(["2026-12-11 14:45", "2026-12-11 14:50", "2026-12-11 14:55"]).tz_localize(
        "Asia/Ho_Chi_Minh").tz_convert("UTC"))
    bar_atc = bar_index(times[:1], STOCK.calendar, STOCK.tf_minutes)
    assert len(find_missing_bars(times, _counts(bar_atc, STOCK, 1000), STOCK)) == 0
    assert list(find_missing_bars(times, {}, STOCK)) == list(bar_atc)


class _FakeDb:
    """Thay app.db: nến giả + dự đoán đã có cho mọi nến trừ khoảng `gap` (service ngừng)."""

    def __init__(self, candles, gap):
        self.candles, self.gap, self.written = candles, gap, []

    @contextmanager
    def connect(self, _url):
        yield None

    def load_bar_times(self, _conn, _asset, _tf, since, until):
        t = self.candles["open_time"].drop_duplicates()
        return t[(t >= since) & (t < until)].reset_index(drop=True)

    def prediction_counts(self, _conn, _asset, _since):
        bars = bar_index(self.candles["open_time"].drop_duplicates(), CRYPTO.calendar, CRYPTO.tf_minutes)
        return _counts([b for b in bars if b not in self.gap], CRYPTO, 3)

    def load_candles(self, _conn, _asset, _tf, since, until):
        c = self.candles
        return c[(c["open_time"] >= since) & (c["open_time"] < until)].reset_index(drop=True)

    def upsert_predictions(self, _conn, rows):
        self.written += rows
        return len(rows)


def _save_version(registry, model, features, trained_at):
    meta = registry.save("crypto", model, {"metrics": {"skill": 0.05, "dir_acc": 0.5}, "features": features})
    path = registry.root / "crypto" / meta["version"] / "meta.json"
    path.write_text(json.dumps({**meta, "trained_at": trained_at.isoformat()}))
    return meta


@pytest.fixture
def setup(tmp_path, monkeypatch):
    now = pd.Timestamp.now(tz="UTC").floor("5min")
    candles = make_candles(symbols=("A", "B", "C"), bars=600, start=(now - pd.Timedelta(minutes=5 * 600)).strftime("%Y-%m-%d %H:%M"))
    features = feature_columns(CRYPTO)
    model, _ = fit_final(training_rows(prepare(candles, CRYPTO), CRYPTO), features, [30], n_jobs=1)
    registry = ModelRegistry(tmp_path)
    switch = now - pd.Timedelta(hours=10)  # bản mới train lúc này; bản cũ train trước khoảng trống
    old = _save_version(registry, model, features, now - pd.Timedelta(hours=30))
    new = _save_version(registry, model, features, switch)

    bars = bar_index(candles["open_time"].drop_duplicates(), CRYPTO.calendar, CRYPTO.tf_minutes)
    gap = set(int(b) for b in bars[-200:-100])  # ~8 giờ ngừng, có lúc trước và sau khi đổi mô hình
    fake = _FakeDb(candles, gap)
    monkeypatch.setattr(backfill, "db", fake)
    settings = Settings(database_url="postgresql://unused", models_dir=str(tmp_path), backfill_hours=48)
    return {"candles": candles, "gap": gap, "fake": fake, "settings": settings, "old": old, "new": new,
            "switch": switch, "model": model}


def test_backfill_fills_gap_with_model_live_at_that_time(setup):
    rows = backfill_asset("crypto", setup["settings"])
    assert rows and setup["fake"].written == rows
    predicted_bars = {
        int(b) for b in bar_index(pd.Series([r["base_time"] for r in _with_base_time(rows)]), "24/7", 5)
    }
    assert predicted_bars == setup["gap"]  # đúng các nến thiếu, không đụng nến đã có dự đoán
    for r in _with_base_time(rows):
        decided = r["base_time"] + pd.Timedelta(minutes=5) + backfill.CLOSE_GRACE
        expected = setup["new"] if decided >= setup["switch"] else setup["old"]
        assert r["model_name"] == expected["model_name"]


def test_backfill_never_looks_ahead(setup):
    """Dự đoán bù của 1 nến = dự đoán tính từ dữ liệu chỉ tới hết nến đó (như lúc chạy thật)."""
    rows = _with_base_time(backfill_asset("crypto", setup["settings"], dry_run=True))
    candles, model = setup["candles"], setup["model"]
    # Cùng mốc bắt đầu đọc nến như backfill (EMA phụ thuộc điểm bắt đầu), chỉ cắt bỏ phần SAU nến cần dự đoán
    start = bar_open_time(min(setup["gap"]), "24/7", 5) - _history_window("24/7", 5)
    for r in rows[:: max(1, len(rows) // 10)]:
        past = candles[(candles["open_time"] >= start) & (candles["open_time"] <= r["base_time"])]
        df = prepare(fill_missing_bars(past, CRYPTO), CRYPTO, with_target=False)
        latest = df[(df["open_time"] == r["base_time"]) & (df["symbol_id"] == r["symbol_id"])]
        meta = {"features": feature_columns(CRYPTO), "metrics": {"dir_acc": 0.5}, "model_name": r["model_name"]}
        (live,) = build_predictions(latest, model, None, meta, CRYPTO)
        assert r["predicted_price"] == pytest.approx(live["predicted_price"], rel=1e-9)
        assert r["base_price"] == live["base_price"]
    assert setup["fake"].written == []  # dry-run không ghi


def test_backfill_skips_bars_without_features_next_time(setup):
    skip = set()
    backfill_asset("crypto", setup["settings"], skip=skip)
    assert skip == set()  # mọi nến thiếu đều bù được -> không có gì để bỏ qua
    setup["fake"].written.clear()
    # Lượt sau: các nến đã bù vẫn bị fake DB báo thiếu nhưng nằm trong skip thì không đọc lại
    skip.update(setup["gap"])
    assert backfill_asset("crypto", setup["settings"], skip=skip) == []


def _with_base_time(rows):
    """Nến gốc của dự đoán crypto = target_time - (horizon + 1) nến."""
    step = pd.Timedelta(minutes=CRYPTO.tf_minutes)
    return [{**r, "base_time": pd.Timestamp(r["target_time"]) - step * (CRYPTO.horizon + 1)} for r in rows]
