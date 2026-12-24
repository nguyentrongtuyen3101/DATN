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


def test_market_trend_not_trained_but_still_computed(candles):
    from app.features import MARKET_FEATURES

    # Bỏ khỏi bộ đặc trưng 24/12/2026, nhưng bản crypto / stock train hôm đó (có mkt_r_*) vẫn cần cột để dự đoán / backfill
    assert all(not set(MARKET_FEATURES) & set(feature_columns(cfg)) for cfg in ASSETS.values())
    assert prepare(candles, CRYPTO)[MARKET_FEATURES].notna().any().all()


def test_market_trend_only_looks_back():
    from app.features import MARKET_FEATURES

    df = make_candles(symbols=("A", "B", "C"), bars=300)
    base = prepare(df, CRYPTO)
    cut = df["open_time"].iloc[200]
    future = df["open_time"] > cut
    shocked = df.copy()
    shocked.loc[future, ["open", "high", "low", "close"]] *= 1.5  # giá tương lai đổi hẳn
    after = prepare(shocked, CRYPTO)
    past = base["open_time"] <= cut
    assert np.allclose(base.loc[past, MARKET_FEATURES], after.loc[past, MARKET_FEATURES], equal_nan=True)
    assert base.loc[past, "mkt_r_72"].notna().any()


def test_market_trend_weighted_by_traded_value():
    df = make_candles(symbols=("A", "B"), bars=200)
    df.loc[df["symbol_id"] == "id-B", "volume"] = 1e-6  # B gần như không có giao dịch
    out = prepare(df, CRYPTO)
    a = out[out["symbol_id"] == "id-A"].dropna(subset=["mkt_r_24", "r_24"])
    # Xu hướng thị trường ~ return của mã chi phối giao dịch
    assert np.allclose(a["mkt_r_24"], a["r_24"], atol=1e-6)


def test_market_trend_barely_moved_by_illiquid_symbols():
    """Lúc train chỉ có mã thanh khoản tốt, lúc dự đoán có mọi mã -> xu hướng thị trường phải gần như nhau."""
    liquid = make_candles(symbols=("A", "B"), bars=200)
    thin = make_candles(symbols=("Z",), bars=200, seed=7).assign(symbol_id="id-Z", ticker="Z")
    thin["volume"] = 0.01
    alone = prepare(liquid, CRYPTO)
    mixed = prepare(pd.concat([liquid, thin], ignore_index=True), CRYPTO)
    a1 = alone[alone["symbol_id"] == "id-A"].set_index("open_time")["mkt_r_24"].dropna()
    a2 = mixed[mixed["symbol_id"] == "id-A"].set_index("open_time")["mkt_r_24"].reindex(a1.index)
    assert np.allclose(a1, a2, atol=1e-4)


def test_market_trend_equal_weight_without_volume_and_spans_atc():
    from app.features import fill_missing_bars

    index = ASSETS["index"]
    days = pd.date_range("2026-10-12", periods=5, freq="B", tz="Asia/Ho_Chi_Minh")
    times = []
    for d in days:
        for t in pd.date_range(d + pd.Timedelta(hours=9), d + pd.Timedelta(hours=14, minutes=45), freq="5min"):
            hm = (t.hour, t.minute)
            if hm < (11, 30) or (13, 0) <= hm < (14, 30) or hm == (14, 45):  # có nghỉ trưa + khoảng ATC
                times.append(t)
    times = pd.DatetimeIndex(times).tz_convert("UTC")
    rng = np.random.default_rng(3)
    frames = []
    for sym, vol in (("X", 1.0), ("Y", 1e9)):  # khối lượng chỉ số là luỹ kế -> không được dùng làm trọng số
        close = 1000 * np.exp(np.cumsum(rng.normal(0, 0.002, len(times))))
        frames.append(pd.DataFrame({"symbol_id": f"id-{sym}", "ticker": sym, "open_time": times, "open": close,
                                    "high": close, "low": close, "close": close, "volume": vol}))
    out = prepare(fill_missing_bars(pd.concat(frames, ignore_index=True), index), index)
    wide = out.pivot(index="open_time", columns="ticker", values="r_6")
    first = out.drop_duplicates("open_time").set_index("open_time")
    trend = first["mkt_r_6"]
    # r_6 = 6 dòng trước; quanh khoảng ATC 6 dòng = 9 ô nến -> chỉ so ở chỗ 6 dòng đúng là 6 ô nến
    span = first["bar"] - first["bar"].shift(6)
    ok = wide.notna().all(axis=1) & trend.notna() & (span == 6)
    assert ok.sum() > 100
    assert np.allclose(trend[ok], wide[ok].mean(axis=1), atol=1e-9)
    # Nến ATC 14:45 vẫn có xu hướng thị trường (khoảng 14:30 - 14:40 không làm mất dữ liệu)
    atc = out[out["open_time"].dt.tz_convert("Asia/Ho_Chi_Minh").dt.strftime("%H:%M") == "14:45"]
    assert atc[["mkt_r_6", "mkt_r_24"]].iloc[1:].notna().all().all()
    local = out["open_time"].dt.tz_convert("Asia/Ho_Chi_Minh")
    later_mornings = out[(local.dt.strftime("%H:%M") == "09:00") & (local.dt.normalize() > local.min().normalize())]
    assert later_mornings["mkt_r_6"].notna().all()  # đầu phiên sau cũng vậy (phiên đầu tiên chưa có lịch sử)
