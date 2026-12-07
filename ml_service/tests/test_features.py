import numpy as np
import pandas as pd

from app.config import ASSETS
from app.features import feature_columns, filter_symbols, prepare, training_rows
from tests.conftest import make_candles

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


def test_dow_not_trained_but_still_computed(candles):
    # Không train bằng thứ trong tuần nữa, nhưng mô hình cũ (bộ đặc trưng có dow) vẫn cần cột này để dự đoán
    assert all("dow" not in feature_columns(cfg) for cfg in ASSETS.values())
    assert prepare(candles, CRYPTO)["dow"].between(0, 6).all()


def test_filter_symbols_drops_illiquid(candles):
    thin = candles.copy()
    thin.loc[thin["symbol_id"] == "id-B", "volume"] = 0.001
    kept = filter_symbols(thin, CRYPTO)
    assert set(kept["symbol_id"]) == {"id-A"}


def test_fill_missing_bars_only_where_market_traded():
    from app.features import fill_missing_bars

    df = make_candles(bars=60)
    # A không có lệnh khớp ở nến 20-24 (B vẫn có) -> điền; cả 2 mã đều thiếu nến 40-44 (collector tắt) -> giữ thiếu
    no_trade = (df["symbol_id"] == "id-A") & df.index.isin(range(20, 25))
    outage = df["open_time"].isin(df["open_time"].iloc[40:45])
    filled = fill_missing_bars(df[~no_trade & ~outage], CRYPTO)

    a = filled[filled["symbol_id"] == "id-A"].reset_index(drop=True)
    assert len(a) == 55  # 60 - 5 nến cả thị trường thiếu
    gap = a.iloc[19:26]
    assert (gap["close"].iloc[1:6] == gap["close"].iloc[0]).all()  # giá giữ bằng nến trước
    assert (gap["volume"].iloc[1:6] == 0).all()
    assert (gap[["open", "high", "low"]].iloc[1:6].to_numpy() == gap["close"].iloc[0]).all()

    segments = prepare(filled, CRYPTO)
    assert segments[segments["symbol_id"] == "id-A"]["segment"].nunique() == 2  # chỉ đứt ở chỗ cả thị trường thiếu


def test_fill_missing_bars_vn_session_and_atc():
    from app.features import fill_missing_bars

    stock = ASSETS["stock"]
    day = pd.date_range("2026-10-12 09:00", "2026-10-12 15:00", freq="5min", tz="Asia/Ho_Chi_Minh")
    # Nến thật của sàn: phiên sáng, phiên chiều tới 14:25, nến ATC 14:45; UPCoM còn khớp 14:50 - 15:00
    keep = [t for t in day if (t.hour, t.minute) < (11, 30) or (13, 0) <= (t.hour, t.minute) < (14, 30)
            or (t.hour, t.minute) >= (14, 45)]
    times = pd.DatetimeIndex(keep).tz_convert("UTC")
    df = pd.DataFrame({"symbol_id": "id-X", "ticker": "X", "open_time": times, "open": 10.0, "high": 10.0,
                       "low": 10.0, "close": 10.0, "volume": 100.0})
    filled = fill_missing_bars(df, stock)
    local = filled["open_time"].dt.tz_convert("Asia/Ho_Chi_Minh")
    assert local.max().strftime("%H:%M") == "14:45"  # bỏ nến sau ATC (UPCoM 14:50 - 15:00)
    assert prepare(filled, stock)["segment"].nunique() == 1  # nghỉ trưa + khoảng ATC không làm đứt đoạn


def test_fill_missing_bars_all_outside_session_is_empty():
    from app.features import fill_missing_bars

    night = pd.date_range("2026-10-12 20:00", periods=3, freq="5min", tz="Asia/Ho_Chi_Minh").tz_convert("UTC")
    df = pd.DataFrame({"symbol_id": "id-X", "ticker": "X", "open_time": night, "open": 1.0, "high": 1.0,
                       "low": 1.0, "close": 1.0, "volume": 1.0})
    assert fill_missing_bars(df, ASSETS["stock"]).empty
