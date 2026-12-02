from contextlib import contextmanager

import pytest

from app import train
from app.config import Settings


@pytest.fixture
def recorded(monkeypatch):
    """Thay kết nối DB bằng danh sách ghi lại các lần train."""
    runs = []

    @contextmanager
    def fake_connect(_url):
        yield None

    monkeypatch.setattr(train.db, "connect", fake_connect)
    monkeypatch.setattr(train.db, "insert_training_run", lambda _conn, run: runs.append(run))
    return runs


def _settings():
    return Settings(database_url="postgresql://test")


def test_records_not_enough_data(monkeypatch, recorded):
    def boom(*_a, **_k):
        raise train.NotEnoughData("[stock] chỉ có 44 mẫu train")

    monkeypatch.setattr(train, "train_asset", boom)
    assert train.train_and_record("stock", _settings()) is None
    assert recorded[0]["status"] == "not_enough_data" and "44 mẫu" in recorded[0]["message"]


def test_records_failure_and_reraises(monkeypatch, recorded):
    def boom(*_a, **_k):
        raise RuntimeError("DB mất kết nối")

    monkeypatch.setattr(train, "train_asset", boom)
    with pytest.raises(RuntimeError):
        train.train_and_record("crypto", _settings())
    assert recorded[0]["status"] == "failed" and "RuntimeError" in recorded[0]["message"]


def test_records_success_with_metrics_without_nan(monkeypatch, recorded):
    meta = {
        "promoted": False,
        "model_name": "xgb-crypto-x",
        "metrics": {"dir_acc": 0.54, "skill": float("nan")},
        "folds": [{"fold": 1, "dir_acc": 0.5, "skill": 0.01, "coverage": 0.8, "n": 10}],
        "data": {"rows": 100, "symbols": 3},
        "feature_importance": {"tod_cos": 0.3, "r_1": 0.1},
    }
    monkeypatch.setattr(train, "train_asset", lambda *_a, **_k: meta)
    assert train.train_and_record("crypto", _settings()) is meta
    run = recorded[0]
    assert run["status"] == "kept_old" and run["model_name"] == "xgb-crypto-x"
    assert run["metrics"]["skill"] is None  # NaN -> null cho JSONB
    assert run["metrics"]["folds_detail"][0]["dir_acc"] == 0.5
    assert run["data"]["feature_importance"] == {"tod_cos": 0.3, "r_1": 0.1}
