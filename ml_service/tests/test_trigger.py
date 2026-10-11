import json

from app.trigger import NewBarDetector, asset_of


def test_asset_of():
    assert asset_of({"source": "binance"}) == "crypto"
    assert asset_of({"source": "ssi", "open": 20000}) == "stock"
    assert asset_of({"source": "ssi", "open": None}) == "index"


def test_new_bar_fires_once_per_bucket():
    fired = []
    detector = NewBarDetector(5, fired.append)
    tick = lambda t: json.dumps({"source": "binance", "recorded_at": t}).encode()  # noqa: E731
    for t in ["2026-10-11T10:00:00Z", "2026-10-11T10:03:00Z", "2026-10-11T10:05:00Z", "2026-10-11T10:04:00Z"]:
        detector.handle(tick(t))
    assert fired == ["crypto", "crypto"]  # 10:00 và 10:05; tick trễ 10:04 không báo lại
