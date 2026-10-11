import numpy as np
import pandas as pd
import pytest


def make_candles(symbols=("A", "B"), bars=400, start="2026-10-05 00:00", freq="5min", seed=0):
    """Nến giả lập: giá đi ngẫu nhiên, đủ cột như db.load_candles trả về."""
    rng = np.random.default_rng(seed)
    frames = []
    times = pd.date_range(start, periods=bars, freq=freq, tz="UTC")
    for i, sym in enumerate(symbols):
        close = 100 * (1 + i) * np.exp(np.cumsum(rng.normal(0, 0.002, bars)))
        open_ = np.r_[close[0], close[:-1]]
        frames.append(
            pd.DataFrame(
                {
                    "symbol_id": f"id-{sym}",
                    "ticker": sym,
                    "open_time": times,
                    "open": open_,
                    "high": np.maximum(open_, close) * 1.001,
                    "low": np.minimum(open_, close) * 0.999,
                    "close": close,
                    "volume": rng.uniform(1_000, 5_000, bars),
                }
            )
        )
    return pd.concat(frames, ignore_index=True)


@pytest.fixture
def candles():
    return make_candles()
