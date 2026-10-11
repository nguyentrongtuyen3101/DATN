"""
Lịch giao dịch: đổi thời điểm mở nến thành "số thứ tự nến" liên tục.

- 24/7 (crypto): số thứ tự = số phút từ epoch / độ dài nến.
- vn (chứng khoán VN): chỉ đếm nến trong phiên 09:00-11:30 và 13:00-14:45 (nến ATC 14:45), ngày làm việc
  thứ 2 - thứ 6. Nến cuối phiên chiều và nến đầu phiên sáng hôm sau là 2 nến LIỀN NHAU - nghỉ trưa / qua đêm
  / cuối tuần không bị coi là thiếu dữ liệu. Ngày lễ chưa có trong lịch: bị coi là đứt đoạn (chỉ mất vài mẫu).
"""

import math

import numpy as np
import pandas as pd

VN_TZ = "Asia/Ho_Chi_Minh"
MORNING_OPEN, MORNING_MINUTES = 9 * 60, 150  # 09:00 - 11:30
AFTERNOON_OPEN, AFTERNOON_MINUTES = 13 * 60, 106  # 13:00 - 14:46 (gồm nến ATC mở lúc 14:45)
_EPOCH_DAY = np.datetime64("2000-01-03", "D")  # thứ Hai
_UNIX_EPOCH = pd.Timestamp("1970-01-01", tz="UTC")


def vn_slots(tf_minutes: int) -> tuple[int, int]:
    """(số nến phiên sáng, số nến cả ngày) - vd nến 5 phút: 30 nến sáng + 22 nến chiều = 52."""
    morning = MORNING_MINUTES // tf_minutes
    afternoon = math.ceil(AFTERNOON_MINUTES / tf_minutes)
    return morning, morning + afternoon


def _to_utc(times) -> pd.Series:
    return pd.Series(pd.to_datetime(times, utc=True)).reset_index(drop=True)


def local_minute_of_day(times) -> np.ndarray:
    local = _to_utc(times).dt.tz_convert(VN_TZ)
    return (local.dt.hour * 60 + local.dt.minute).to_numpy()


def bar_index(times, calendar: str, tf_minutes: int) -> np.ndarray:
    """Số thứ tự nến (int64) của từng thời điểm mở nến; 2 nến liền nhau theo lịch giao dịch chênh nhau 1."""
    t = _to_utc(times)
    if calendar == "24/7":
        minutes = (t - _UNIX_EPOCH) // pd.Timedelta(minutes=1)
        return (minutes // tf_minutes).to_numpy(dtype="int64")

    morning, per_day = vn_slots(tf_minutes)
    local = t.dt.tz_convert(VN_TZ)
    minute = (local.dt.hour * 60 + local.dt.minute).to_numpy()
    afternoon_end = AFTERNOON_OPEN + AFTERNOON_MINUTES
    slot = np.select(
        [
            minute < MORNING_OPEN,
            minute < MORNING_OPEN + MORNING_MINUTES,
            minute < AFTERNOON_OPEN,
            minute < afternoon_end,
        ],
        [
            0,  # trước giờ mở cửa: như nến đầu ngày
            (minute - MORNING_OPEN) // tf_minutes,
            morning,  # nghỉ trưa: như nến đầu phiên chiều
            morning + (minute - AFTERNOON_OPEN) // tf_minutes,
        ],
        default=per_day,  # sau giờ đóng cửa: như nến đầu ngày hôm sau
    )
    days = local.dt.tz_localize(None).dt.normalize().to_numpy().astype("datetime64[D]")
    day_index = np.busday_count(_EPOCH_DAY, days)
    return (day_index * per_day + slot).astype("int64")


def bar_open_time(index: int, calendar: str, tf_minutes: int) -> pd.Timestamp:
    """Ngược với bar_index: thời điểm mở (UTC) của nến có số thứ tự index."""
    if calendar == "24/7":
        return _UNIX_EPOCH + pd.Timedelta(minutes=int(index) * tf_minutes)

    morning, per_day = vn_slots(tf_minutes)
    day, slot = divmod(int(index), per_day)
    date = np.busday_offset(_EPOCH_DAY, day, roll="forward")
    if slot < morning:
        minute = MORNING_OPEN + slot * tf_minutes
    else:
        minute = AFTERNOON_OPEN + (slot - morning) * tf_minutes
    local = pd.Timestamp(date).tz_localize(VN_TZ) + pd.Timedelta(minutes=minute)
    return local.tz_convert("UTC")


def target_time(index: int, horizon: int, calendar: str, tf_minutes: int) -> pd.Timestamp:
    """Thời điểm giá dự đoán ứng với: lúc ĐÓNG của nến thứ index + horizon (UTC)."""
    return bar_open_time(index + horizon, calendar, tf_minutes) + pd.Timedelta(minutes=tf_minutes)
