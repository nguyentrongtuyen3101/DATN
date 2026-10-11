import pandas as pd

from app.calendar import bar_index, bar_open_time, target_time, vn_slots


def vn(ts):
    return pd.Timestamp(ts, tz="Asia/Ho_Chi_Minh")


def test_vn_slots_5m():
    assert vn_slots(5) == (30, 52)  # 30 nến sáng + 22 nến chiều (gồm ATC 14:45)


def test_vn_breaks_are_contiguous():
    times = [vn("2026-10-09 11:25"), vn("2026-10-09 13:00"), vn("2026-10-09 14:45"), vn("2026-10-12 09:00")]
    idx = bar_index(times, "vn", 5)
    # nghỉ trưa, qua đêm + cuối tuần (thứ 6 -> thứ 2) đều liền nhau
    assert list(idx[1:] - idx[:-1]) == [1, 21, 1]


def test_vn_roundtrip_and_target():
    t = vn("2026-10-09 14:40")
    i = int(bar_index([t], "vn", 5)[0])
    assert bar_open_time(i, "vn", 5) == t.tz_convert("UTC")
    # 14:40 + 6 nến: 14:45 rồi sang thứ 2 09:00..09:20 -> giá lúc đóng nến 09:20 = 09:25
    assert target_time(i, 6, "vn", 5) == vn("2026-10-12 09:25").tz_convert("UTC")


def test_crypto_target():
    t = pd.Timestamp("2026-10-10 23:55", tz="UTC")
    i = int(bar_index([t], "24/7", 5)[0])
    assert target_time(i, 12, "24/7", 5) == pd.Timestamp("2026-10-11 01:00", tz="UTC")
