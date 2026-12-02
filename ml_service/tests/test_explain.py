import numpy as np

from app.config import ASSETS
from app.explain import TIME_OF_DAY, explain
from app.features import feature_columns, prepare, training_rows
from app.model import ModelRegistry, fit_final, fit_quantile, interval_metrics
from tests.conftest import make_candles

CRYPTO = ASSETS["crypto"]


def _data():
    return training_rows(prepare(make_candles(bars=500), CRYPTO), CRYPTO)


def test_explain_top_contributions_and_time_of_day_merged():
    data = _data()
    features = feature_columns(CRYPTO)
    model, _ = fit_final(data, features, [40], n_jobs=1)
    X = data[features].head(5)
    reasons = explain(model, X, np.full(5, 600.0), top=3)

    assert len(reasons) == 5 and all(len(r) == 3 for r in reasons)
    for r in reasons:
        assert abs(r[0]["contribution"]) >= abs(r[1]["contribution"]) >= abs(r[2]["contribution"])
        assert not {"tod_sin", "tod_cos"} & {it["feature"] for it in r}  # đã gộp thành time_of_day

    # Toàn bộ đóng góp (không cắt top) cộng bias = đúng dự đoán của mô hình
    full = explain(model, X, np.full(5, 600.0), top=100)
    bias = model.get_booster().predict(__import__("xgboost").DMatrix(X), pred_contribs=True)[:, -1]
    total = np.array([sum(it["contribution"] for it in r) for r in full]) + bias
    assert np.allclose(total, model.predict(X), atol=1e-5)
    assert any(it["feature"] == TIME_OF_DAY and it["value"] == 600.0 for it in full[0])


def test_quantile_interval_and_registry_roundtrip(tmp_path):
    data = _data()
    features = feature_columns(CRYPTO)
    model, n = fit_final(data, features, [40], n_jobs=1)
    quantile = fit_quantile(data[features], data["target"], 1, n)
    bounds = quantile.predict(data[features])
    assert bounds.shape == (len(data), 2)

    m = interval_metrics(data["target"], bounds)
    assert 0.5 < m["coverage"] <= 1.0 and m["interval_width"] > 0  # trên chính tập train: phủ phần lớn

    registry = ModelRegistry(tmp_path)
    meta = registry.save("crypto", model, {"metrics": {"skill": 0.0}, "features": features}, quantile_model=quantile)
    loaded = registry.load_quantile("crypto", meta)
    assert np.allclose(loaded.predict(data[features].head(3)), quantile.predict(data[features].head(3)))


def test_interval_metrics_coverage():
    y = np.array([0.0, 0.5, 2.0])
    bounds = np.array([[1.0, -1.0], [0.0, 1.0], [0.0, 1.0]])  # cận chưa sắp -> tự sắp
    m = interval_metrics(y, bounds)
    assert np.isclose(m["coverage"], 2 / 3) and np.isclose(m["interval_width"], 4 / 3)
