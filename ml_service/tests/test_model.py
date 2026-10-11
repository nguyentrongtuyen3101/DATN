import numpy as np
import pandas as pd

from app.config import ASSETS
from app.features import feature_columns, prepare, training_rows
from app.model import ModelRegistry, fit_final, regression_metrics, summarize, walk_forward
from tests.conftest import make_candles

CRYPTO = ASSETS["crypto"]


def test_metrics_naive_and_direction():
    y = np.array([0.01, -0.02, 0.03, -0.01])
    m = regression_metrics(y, y * 0.5)
    assert m["dir_acc"] == 1.0
    assert m["skill"] > 0
    assert regression_metrics(y, np.zeros(4))["skill"] == 0.0


def test_walk_forward_never_trains_on_future():
    data = training_rows(prepare(make_candles(symbols=("A", "B", "C"), bars=900), CRYPTO), CRYPTO)
    folds, best = walk_forward(data, feature_columns(CRYPTO), CRYPTO.horizon, n_folds=3, n_jobs=1)
    assert len(folds) == 3 and len(best) == 3
    for f in folds:
        assert f["n"] > 0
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
