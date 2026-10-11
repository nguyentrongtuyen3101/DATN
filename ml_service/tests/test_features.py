import numpy as np

from app.config import ASSETS
from app.features import feature_columns, filter_symbols, prepare, training_rows

CRYPTO = ASSETS["crypto"]


def test_target_is_future_log_return(candles):
    df = prepare(candles, CRYPTO)
    a = df[df["symbol_id"] == "id-A"].reset_index(drop=True)
    h = CRYPTO.horizon
    expected = np.log(a.loc[10 + h, "close"] / a.loc[10, "close"])
    assert np.isclose(a.loc[10, "target"], expected)
    assert a["target"].tail(h).isna().all()  # chưa có giá tương lai -> không có nhãn


def test_no_leak_across_symbols_or_gaps(candles):
    # bỏ 10 nến giữa chuỗi của A -> đứt đoạn: không được tính return / nhãn bắc cầu qua chỗ thiếu
    gap = candles[~((candles["symbol_id"] == "id-A") & candles.index.isin(range(200, 210)))]
    df = prepare(gap, CRYPTO)
    a = df[df["symbol_id"] == "id-A"].reset_index(drop=True)
    assert a["segment"].nunique() == 2
    first_of_second = a[a["segment"] == a["segment"].max()].index[0]
    assert np.isnan(a.loc[first_of_second, "r_1"])
    assert a.loc[first_of_second - CRYPTO.horizon : first_of_second - 1, "target"].isna().all()
    b = df[df["symbol_id"] == "id-B"]
    assert np.isnan(b["r_1"].iloc[0])  # nến đầu của B không lấy giá cuối của A


def test_training_rows_complete(candles):
    rows = training_rows(prepare(candles, CRYPTO), CRYPTO)
    assert len(rows) > 0
    assert not rows[feature_columns(CRYPTO) + ["target"]].isna().any().any()
    assert rows["rsi_14"].between(0, 1).all()


def test_index_has_no_volume_features():
    assert "vol_z_48" not in feature_columns(ASSETS["index"])


def test_filter_symbols_drops_illiquid(candles):
    thin = candles.copy()
    thin.loc[thin["symbol_id"] == "id-B", "volume"] = 0.001
    kept = filter_symbols(thin, CRYPTO)
    assert set(kept["symbol_id"]) == {"id-A"}
