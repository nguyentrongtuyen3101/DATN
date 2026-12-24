import numpy as np
import pandas as pd

from app.config import ASSETS
from app.features import feature_columns, prepare, training_rows
from app.model import (
    ModelRegistry,
    _fit,
    fit_quantile,
    compare_with_current,
    fit_final,
    regression_metrics,
    summarize,
    walk_forward,
)
from tests.conftest import make_candles

CRYPTO = ASSETS["crypto"]


def test_metrics_naive_and_direction():
    y = np.array([0.01, -0.02, 0.03, -0.01])
    m = regression_metrics(y, y * 0.5)
    assert m["dir_acc"] == 1.0
    assert m["skill"] > 0
    assert regression_metrics(y, np.zeros(4))["skill"] == 0.0
    # Mốc "luôn đoán theo chiều lúc train" không nhìn đoạn kiểm tra: lúc train giảm nhiều mà kiểm tra tăng 3/4 -> 25%
    assert np.isnan(m["dir_baseline"])  # không biết chiều lúc train
    rising = np.array([0.01, 0.02, 0.03, -0.01])
    assert regression_metrics(rising, np.ones(4), guess_up=True)["dir_baseline"] == 0.75
    assert regression_metrics(rising, np.ones(4), guess_up=False)["dir_baseline"] == 0.25


def test_majority_up_ignores_flat_rows():
    from app.model import majority_up

    assert majority_up(np.array([0.0, 0.0, 0.0, -0.01, 0.02, 0.03])) is True
    assert majority_up(np.array([0.0, -0.01, -0.02, 0.01])) is False
    assert majority_up(np.zeros(3)) is None


def test_model_does_not_learn_training_drift():
    """Giai đoạn train giảm đều (như tuần 12/10/2026), đặc trưng không có thông tin -> dự đoán quanh 0 cả 2 chiều,
    không phải luôn "giảm" (dir_acc khi đó chỉ là tỉ lệ số lần giá giảm)."""
    rng = np.random.default_rng(1)
    n = 4000
    X = pd.DataFrame(rng.normal(size=(n, 4)), columns=list("abcd"))
    y = pd.Series(-0.004 + rng.normal(0, 0.01, n))
    times = pd.Series(pd.date_range("2026-10-12", periods=n, freq="5min", tz="UTC"))
    for model in (_fit(X, y, times, n_jobs=1)[0], _fit(X, y, times, n_jobs=1, n_estimators=50)[0]):
        pred = model.predict(X)
        assert abs(pred.mean()) < 0.001, pred.mean()
        assert 0.2 < (pred > 0).mean() < 0.8
    bounds = fit_quantile(X, y, n_jobs=1, n_estimators=50).predict(X)
    assert abs(bounds.mean()) < 0.002  # khoảng dự đoán cũng bao quanh 0, không lệch theo xu hướng


def test_walk_forward_never_trains_on_future():
    data = training_rows(prepare(make_candles(symbols=("A", "B", "C"), bars=900), CRYPTO), CRYPTO)
    folds, best, last_model = walk_forward(data, feature_columns(CRYPTO), CRYPTO.horizon, n_folds=3, n_jobs=1)
    assert len(folds) == 3 and len(best) == 3
    assert last_model is not None
    for f in folds:
        assert f["n"] > 0
        assert 0 <= f["dir_baseline"] <= 1  # chiều chiếm đa số của phần train, chấm trên đoạn kiểm tra
    # dữ liệu ngẫu nhiên: không có gì để học -> dir_acc quanh 0.5
    assert 0.35 < summarize(folds)["dir_acc"] < 0.65


def test_registry_keeps_better_model(tmp_path):
    data = training_rows(prepare(make_candles(bars=500), CRYPTO), CRYPTO)
    features = feature_columns(CRYPTO)
    model, _ = fit_final(data, features, [30], n_jobs=1)
    registry = ModelRegistry(tmp_path)

    good = registry.save("crypto", model, {"metrics": {"skill": 0.05}, "features": features})
    assert good["promoted"]
    worse = registry.save("crypto", model, {"metrics": {"skill": -0.10}, "features": features})
    assert not worse["promoted"]
    assert registry.current_meta("crypto")["version"] == good["version"]
    loaded, meta = registry.load_current("crypto")
    assert np.allclose(loaded.predict(data[features].head(5)), model.predict(data[features].head(5)))


def _old_model(registry, data, cutoff):
    """Mô hình "đang chạy" học dữ liệu tới cutoff, bộ đặc trưng cũ (còn dow) như bản trước 7/12/2026."""
    old_features = feature_columns(CRYPTO) + ["dow"]
    seen = data[data["open_time"] <= cutoff]
    model, _ = fit_final(seen, old_features, [30], n_jobs=1)
    return registry.save(
        "crypto", model, {"metrics": {"skill": 0.5}, "features": old_features, "data": {"to": str(cutoff)}}
    )


def test_compare_uses_only_rows_unseen_by_both_models(tmp_path):
    data = training_rows(prepare(make_candles(symbols=("A", "B", "C"), bars=900), CRYPTO), CRYPTO)
    features = feature_columns(CRYPTO)
    registry = ModelRegistry(tmp_path)
    times = np.sort(data["open_time"].unique())
    cutoff = pd.Timestamp(times[int(len(times) * 0.8)])
    _old_model(registry, data, cutoff)

    folds, _, fold_model = walk_forward(data, features, CRYPTO.horizon, n_folds=3, n_jobs=1)
    cmp = compare_with_current(registry, "crypto", data, folds, fold_model, features)
    assert cmp is not None
    # mới hơn dữ liệu bản cũ đã học VÀ nằm trong đoạn kiểm tra cuối (mô hình lượt cuối chưa thấy)
    assert pd.Timestamp(cmp["from"]) > cutoff
    assert pd.Timestamp(cmp["from"]) >= pd.Timestamp(folds[-1]["test_from"])
    unseen = (data["open_time"] > cutoff) & (data["open_time"] >= pd.Timestamp(folds[-1]["test_from"]))
    assert cmp["rows"] == int(unseen.sum())
    assert np.isfinite(cmp["new"]["skill"]) and np.isfinite(cmp["old"]["skill"])


def test_compare_needs_enough_bars_not_just_rows(tmp_path):
    """Nhiều mã x ít nến vẫn đủ COMPARE_MIN_ROWS dòng nhưng chỉ là vài phút dữ liệu -> không so, dùng skill tự báo."""
    from app.train import compare_min_bars

    data = training_rows(prepare(make_candles(symbols=("A", "B", "C"), bars=900), CRYPTO), CRYPTO)
    features = feature_columns(CRYPTO)
    registry = ModelRegistry(tmp_path)
    times = np.sort(data["open_time"].unique())
    _old_model(registry, data, pd.Timestamp(times[int(len(times) * 0.8)]))
    folds, _, fold_model = walk_forward(data, features, CRYPTO.horizon, n_folds=3, n_jobs=1)

    cmp = compare_with_current(registry, "crypto", data, folds, fold_model, features)
    assert cmp is not None and cmp["bars"] < 10_000
    assert compare_with_current(registry, "crypto", data, folds, fold_model, features, min_bars=cmp["bars"] + 1) is None
    assert compare_min_bars(CRYPTO) == 144 and compare_min_bars(ASSETS["stock"]) == 26


def test_compare_skipped_without_new_data(tmp_path):
    data = training_rows(prepare(make_candles(symbols=("A", "B", "C"), bars=900), CRYPTO), CRYPTO)
    features = feature_columns(CRYPTO)
    registry = ModelRegistry(tmp_path)
    _old_model(registry, data, pd.Timestamp(data["open_time"].max()))  # bản cũ đã học hết dữ liệu

    folds, _, fold_model = walk_forward(data, features, CRYPTO.horizon, n_folds=3, n_jobs=1)
    assert compare_with_current(registry, "crypto", data, folds, fold_model, features) is None


def test_promotion_uses_same_data_comparison(tmp_path):
    data = training_rows(prepare(make_candles(bars=500), CRYPTO), CRYPTO)
    features = feature_columns(CRYPTO)
    model, _ = fit_final(data, features, [30], n_jobs=1)
    registry = ModelRegistry(tmp_path)
    registry.save("crypto", model, {"metrics": {"skill": 0.05}, "features": features})

    # skill tự báo thấp hơn nhiều (giai đoạn kiểm tra khó hơn) nhưng trên cùng dữ liệu bản mới không kém -> thay
    same = {"new": {"skill": 0.01}, "old": {"skill": 0.0}}
    meta = registry.save("crypto", model, {"metrics": {"skill": -0.10}, "features": features}, comparison=same)
    assert meta["promoted"] and meta["promotion"]["basis"] == "same_data"

    # trên cùng dữ liệu bản mới kém rõ -> giữ bản cũ
    worse = {"new": {"skill": -0.10}, "old": {"skill": 0.0}}
    meta = registry.save("crypto", model, {"metrics": {"skill": 0.50}, "features": features}, comparison=worse)
    assert not meta["promoted"]
