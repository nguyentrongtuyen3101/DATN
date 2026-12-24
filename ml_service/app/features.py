"""
Đặc trưng + nhãn từ nến.

Mô hình học % thay đổi (log-return) thay vì giá tuyệt đối: BTC 83.000 USDT và coin 0,1 USDT cùng quy về
"tăng 0,5%" -> 1 mô hình dùng chung cho mọi mã cùng loại tài sản.

Mọi phép tính cuộn (rolling, EMA, shift) làm trong từng "đoạn" = chuỗi nến liền mạch của 1 mã: không lấy dữ
liệu của mã khác, không bắc cầu qua chỗ thiếu nến (collector tắt, mã không giao dịch).
"""

import numpy as np
import pandas as pd

from .calendar import (
    AFTERNOON_MINUTES,
    AFTERNOON_OPEN,
    MORNING_MINUTES,
    MORNING_OPEN,
    bar_index,
    local_minute_of_day,
)
from .config import AssetConfig

PRICE_FEATURES = [
    "r_1",  # log-return 1, 3, 6, 12, 24 nến gần nhất
    "r_3",
    "r_6",
    "r_12",
    "r_24",
    "vol_12",  # độ lệch chuẩn return 12 / 48 nến (biến động)
    "vol_48",
    "rsi_14",  # RSI(14) / 100
    "macd_hist",  # MACD histogram (12, 26, 9) / giá
    "bb_pctb",  # vị trí giá trong dải Bollinger (20, 2)
    "range_pct",  # (cao - thấp) / giá của nến
    "close_pos",  # giá đóng nằm đâu trong nến: 0 = đáy, 1 = đỉnh
    "dist_sma_48",  # khoảng cách giá tới trung bình 48 nến
]
VOLUME_FEATURES = [
    "vol_z_48",  # log khối lượng so với trung bình 48 nến (z-score)
    "vol_ratio_12",  # log(khối lượng / trung bình 12 nến)
]
# Giờ trong ngày (dạng vòng). Bỏ "dow" (thứ trong tuần) từ 7/12/2026: mới ~8 tuần dữ liệu = ~8 mẫu mỗi thứ, mô hình
# học thuộc (dow đứng đầu độ quan trọng ở cổ phiếu / chỉ số, ~14% ở crypto) thay vì học quy luật.
TIME_FEATURES = ["tod_sin", "tod_cos"]
# Xu hướng chung của cả thị trường (mọi mã cùng loại) trong 6 / 24 / 72 nến gần nhất: log-return trung bình có trọng
# số theo giá trị giao dịch. Thử train ngày 24/12/2026 rồi BỎ khỏi bộ đặc trưng: mọi mã cùng 1 giá trị tại 1 thời điểm
# -> với ~32 ngày dữ liệu nó thành "nhãn ngày giờ", mô hình học thuộc từng ngày (corr crypto 0,024 -> -0,006, stock
# 0,118 -> 0,087, index lượt 4 skill -0,155). Thử lại khi có nhiều tháng dữ liệu (nhiều đợt xu hướng khác nhau).
# Vẫn tính trong prepare: bản crypto / stock train 24/12/2026 09:04 (có mkt_r_*) còn trong registry ~7 ngày,
# dự đoán / backfill bằng chúng cần các cột này. Bỏ phần tính được khi các bản đó đã bị xoá (sau 31/12/2026).
MARKET_WINDOWS = (6, 24, 72)
MARKET_FEATURES = [f"mkt_r_{k}" for k in MARKET_WINDOWS]
# Cửa sổ trung bình giá trị giao dịch làm trọng số (mã thanh khoản cao chi phối, mã ít giao dịch gần như không tính
# -> lúc train (chỉ mã thanh khoản tốt) và lúc dự đoán (mọi mã) ra cùng 1 xu hướng thị trường)
MARKET_WEIGHT_BARS = 48
# Số nến tối thiểu có dữ liệu trong cửa sổ để tính xu hướng thị trường (sau khi collector đứt không phải chờ đủ 72 nến)
MARKET_MIN_BARS = 24

# Số nến đầu mỗi đoạn chưa đủ dữ liệu để tính đặc trưng (cửa sổ dài nhất 48, MACD cần 26 + 9)
WARMUP_BARS = 48
# Số nến lịch sử cần đọc để đủ mọi đặc trưng (cả cửa sổ xu hướng thị trường dài nhất)
HISTORY_BARS = max(WARMUP_BARS, max(MARKET_WINDOWS))


def feature_columns(cfg: AssetConfig) -> list[str]:
    return PRICE_FEATURES + (VOLUME_FEATURES if cfg.use_volume else []) + TIME_FEATURES


def filter_symbols(df: pd.DataFrame, cfg: AssetConfig) -> pd.DataFrame:
    """Bỏ mã quá ít nến / thanh khoản quá thấp / giá quá nhỏ - dữ liệu của chúng chủ yếu là nhiễu."""
    if df.empty:
        return df
    stats = df.assign(value=df["close"] * df["volume"]).groupby("symbol_id").agg(
        bars=("close", "size"), median_value=("value", "median"), last_price=("close", "last")
    )
    keep = stats["bars"] >= cfg.min_bars
    if cfg.min_median_value > 0:
        keep &= stats["median_value"] >= cfg.min_median_value
    if cfg.min_price > 0:
        keep &= stats["last_price"] >= cfg.min_price
    return df[df["symbol_id"].isin(stats.index[keep])]


def session_mask(open_time, cfg: AssetConfig) -> np.ndarray:
    """True = nến nằm trong giờ giao dịch (lịch "vn": 09:00-11:30, 13:00-14:45 gồm nến ATC; "24/7": mọi nến)."""
    if cfg.calendar != "vn":
        return np.ones(len(open_time), dtype=bool)
    minute = local_minute_of_day(open_time)
    return ((minute >= MORNING_OPEN) & (minute < MORNING_OPEN + MORNING_MINUTES)) | (
        (minute >= AFTERNOON_OPEN) & (minute < AFTERNOON_OPEN + AFTERNOON_MINUTES)
    )


def fill_missing_bars(df: pd.DataFrame, cfg: AssetConfig) -> pd.DataFrame:
    """
    Điền nến thiếu do mã KHÔNG CÓ LỆNH KHỚP trong khung đó (mã ít thanh khoản): thời điểm cả thị trường vẫn có
    nến (mã khác cùng loại có dữ liệu) mà riêng mã này không có -> giá giữ bằng giá đóng cửa nến trước,
    khối lượng 0. Mỗi mã được điền từ nến đầu tiên của nó tới nến mới nhất của cả thị trường.
    Khoảng CẢ thị trường không có nến (collector tắt) không điền -> prepare vẫn coi là đứt đoạn.
    Lịch "vn": bỏ nến ngoài giờ giao dịch (trước 09:00, nghỉ trưa, sau nến ATC 14:45 - vd UPCoM khớp tới 15:00):
    bar_index dồn chúng vào nến đầu phiên kế tiếp, giữ lại sẽ trùng số thứ tự nến và làm đứt đoạn mỗi ngày.
    """
    if df.empty:
        return df
    if cfg.calendar == "vn":
        df = df[session_mask(df["open_time"], cfg)]
        if df.empty:  # vd dự đoán lúc nửa đêm chỉ còn nến ngoài giờ
            return df

    df = df.assign(bar=bar_index(df["open_time"], cfg.calendar, cfg.tf_minutes))
    # Mọi nến của thị trường: số thứ tự nến -> thời điểm mở nến
    market = df.drop_duplicates("bar").set_index("bar")["open_time"].sort_index()
    last_bar = market.index[-1]

    frames = []
    for symbol_id, g in df.groupby("symbol_id", sort=False):
        g = g.drop_duplicates("bar", keep="last").set_index("bar").sort_index()
        bars = market.loc[g.index[0] : last_bar].index
        g = g.reindex(bars)
        g["open_time"] = market.loc[bars].to_numpy()
        g["symbol_id"] = symbol_id
        g["ticker"] = g["ticker"].ffill()
        g["close"] = g["close"].ffill()
        for col in ("open", "high", "low"):
            g[col] = g[col].fillna(g["close"])
        g["volume"] = g["volume"].fillna(0.0)
        frames.append(g.reset_index(drop=True))
    return pd.concat(frames, ignore_index=True)[df.columns.drop("bar")]


def _seg(df: pd.DataFrame, col: str):
    return df.groupby("segment", sort=False)[col]


def _rolling(df: pd.DataFrame, col: str, window: int, how: str) -> pd.Series:
    return _seg(df, col).transform(lambda s: getattr(s.rolling(window, min_periods=window), how)())


def _ema(df: pd.DataFrame, col: str, span: int) -> pd.Series:
    return _seg(df, col).transform(lambda s: s.ewm(span=span, adjust=False, min_periods=span).mean())


def _wilder(df: pd.DataFrame, col: str, period: int) -> pd.Series:
    return _seg(df, col).transform(lambda s: s.ewm(alpha=1 / period, adjust=False, min_periods=period).mean())


def _market_trend(df: pd.DataFrame, cfg: AssetConfig) -> pd.DataFrame:
    """
    Cột mkt_r_<k> = tổng log-return của "cả thị trường" trong k nến tới hết nến hiện tại (chỉ nhìn quá khứ).
    Return thị trường mỗi nến = trung bình r_1 của mọi mã có nến đó, trọng số = giá trị giao dịch TB MARKET_WEIGHT_BARS
    nến gần nhất của mã (chỉ số không có khối lượng thật -> trọng số bằng nhau). Nến cả thị trường không có dữ liệu
    (khoảng ATC, collector tắt) không cộng gì; cần ít nhất MARKET_MIN_BARS nến có dữ liệu trong cửa sổ.
    """
    if cfg.use_volume:
        value = (df["close"] * df["volume"]).clip(lower=0)
        weight = value.groupby(df["segment"], sort=False).transform(
            lambda s: s.rolling(MARKET_WEIGHT_BARS, min_periods=1).mean()
        )
    else:
        weight = pd.Series(1.0, index=df.index)
    ok = df["r_1"].notna() & (weight > 0)
    per_bar = (
        pd.DataFrame({"bar": df.loc[ok, "bar"], "wr": df.loc[ok, "r_1"] * weight[ok], "w": weight[ok]})
        .groupby("bar")
        .sum()
    )
    out = pd.DataFrame(index=df.index, columns=MARKET_FEATURES, dtype=float)
    if per_bar.empty:
        return out
    market = (per_bar["wr"] / per_bar["w"]).reindex(range(int(per_bar.index.min()), int(per_bar.index.max()) + 1))
    # Khoảng trống ngắn (khoảng ATC 14:30 - 14:40: không khớp lệnh liên tục) = return 0 - nến kế tiếp đã gồm cả biến
    # động của khoảng đó. Không điền thì cửa sổ ngắn thiếu nến -> nến ATC + đầu phiên sau mất đặc trưng, không dự đoán.
    # Khoảng trống dài (collector tắt) giữ trống như ở prepare.
    missing = market.isna()
    run_len = missing.groupby((~missing).cumsum()).transform("sum")
    market = market.mask(missing & (run_len <= cfg.max_gap_bars), 0.0)
    for k, col in zip(MARKET_WINDOWS, MARKET_FEATURES):
        trend = market.rolling(k, min_periods=min(k, MARKET_MIN_BARS)).sum()
        out[col] = df["bar"].map(trend).to_numpy()
    return out


def prepare(df: pd.DataFrame, cfg: AssetConfig, with_target: bool = True) -> pd.DataFrame:
    """
    Nến [symbol_id, open_time, open, high, low, close, volume, ...] -> thêm cột bar, segment, đặc trưng
    và (with_target) nhãn "target" = log-return sau cfg.horizon nến. Dòng chưa đủ dữ liệu có giá trị NaN.
    """
    df = df.sort_values(["symbol_id", "open_time"]).reset_index(drop=True)
    if df.empty:
        return df

    # Đoạn liền mạch: mã mới, hoặc cách nến trước quá max_gap_bars nến theo lịch giao dịch
    df["bar"] = bar_index(df["open_time"], cfg.calendar, cfg.tf_minutes)
    gap = df.groupby("symbol_id", sort=False)["bar"].diff()
    new_segment = gap.isna() | (gap <= 0) | (gap > cfg.max_gap_bars)
    df["segment"] = new_segment.cumsum()  # dữ liệu đã sắp theo mã -> số đoạn là duy nhất trên toàn bảng

    close = df["close"]
    df["_lc"] = np.log(close)
    for k in (1, 3, 6, 12, 24):
        df[f"r_{k}"] = df["_lc"] - _seg(df, "_lc").shift(k)
    df["vol_12"] = _rolling(df, "r_1", 12, "std")
    df["vol_48"] = _rolling(df, "r_1", 48, "std")

    # RSI / 100 = trung bình tăng / (trung bình tăng + trung bình giảm), làm mượt kiểu Wilder
    delta = _seg(df, "close").diff()
    df["_gain"] = delta.clip(lower=0)
    df["_loss"] = (-delta).clip(lower=0)
    avg_gain = _wilder(df, "_gain", 14)
    avg_loss = _wilder(df, "_loss", 14)
    total = avg_gain + avg_loss
    df["rsi_14"] = np.where(total > 0, avg_gain / total.where(total > 0), 0.5)
    df.loc[avg_gain.isna(), "rsi_14"] = np.nan

    df["_macd"] = _ema(df, "close", 12) - _ema(df, "close", 26)
    df["macd_hist"] = (df["_macd"] - _ema(df, "_macd", 9)) / close

    sma20 = _rolling(df, "close", 20, "mean")
    std20 = _rolling(df, "close", 20, "std")
    df["bb_pctb"] = np.where(std20 > 0, (close - (sma20 - 2 * std20)) / (4 * std20.where(std20 > 0)), 0.5)
    df.loc[std20.isna(), "bb_pctb"] = np.nan

    high_low = df["high"] - df["low"]
    df["range_pct"] = high_low / close
    df["close_pos"] = np.where(high_low > 0, (close - df["low"]) / high_low.where(high_low > 0), 0.5)
    df["dist_sma_48"] = close / _rolling(df, "close", 48, "mean") - 1

    if cfg.use_volume:
        df["_lv"] = np.log1p(df["volume"].clip(lower=0))
        mean_lv = _rolling(df, "_lv", 48, "mean")
        std_lv = _rolling(df, "_lv", 48, "std")
        df["vol_z_48"] = np.where(std_lv > 0, (df["_lv"] - mean_lv) / std_lv.where(std_lv > 0), 0.0)
        df.loc[std_lv.isna(), "vol_z_48"] = np.nan
        mean_v = _rolling(df, "volume", 12, "mean")
        df["vol_ratio_12"] = np.log1p(df["volume"]) - np.log1p(mean_v)

    minute = local_minute_of_day(df["open_time"])
    df["tod_sin"] = np.sin(2 * np.pi * minute / 1440)
    df["tod_cos"] = np.cos(2 * np.pi * minute / 1440)
    # Không còn trong TIME_FEATURES nhưng vẫn tính: mô hình train trước 7/12/2026 (lưu bộ đặc trưng có dow) vẫn
    # dự đoán được cho tới lượt train mới thay thế
    df["dow"] = df["open_time"].dt.tz_convert("Asia/Ho_Chi_Minh").dt.day_of_week.to_numpy()
    df[MARKET_FEATURES] = _market_trend(df, cfg)

    if with_target:
        df["target"] = _seg(df, "_lc").shift(-cfg.horizon) - df["_lc"]

    features = feature_columns(cfg)
    df[features] = df[features].replace([np.inf, -np.inf], np.nan)
    return df.drop(columns=[c for c in df.columns if c.startswith("_")])


def training_rows(df: pd.DataFrame, cfg: AssetConfig) -> pd.DataFrame:
    """Dòng dùng được để train: đủ mọi đặc trưng và đã có nhãn (nến tương lai đã đóng)."""
    return df.dropna(subset=feature_columns(cfg) + ["target"]).reset_index(drop=True)
