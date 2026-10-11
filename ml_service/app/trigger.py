"""
Tín hiệu "có nến mới" từ RabbitMQ (queue ml-service-queue của exchange raw-prices, theo kiến trúc).

Queue nhận MỌI tick giá (crypto ~1 bản tin / giây / cặp). Service không tự gộp nến (backend đã làm) mà chỉ
dùng tick làm đồng hồ: tick đầu tiên thuộc khung 5 phút mới của 1 loại tài sản -> báo on_new_bar(loại);
dự đoán đọc nến đã gộp từ Postgres. Đọc liên tục cũng giúp queue không phình (trước đây chưa có ai đọc).
"""

import asyncio
import json
import logging
from collections.abc import Callable
from datetime import datetime

import aio_pika

log = logging.getLogger(__name__)

RECONNECT_DELAY_SECONDS = 10


def asset_of(message: dict) -> str | None:
    """Loại tài sản của 1 tick theo định dạng Data_Collector: crypto từ Binance; SSI: chỉ số không có giá mở."""
    source = message.get("source")
    if source == "binance":
        return "crypto"
    if source == "ssi":
        return "index" if message.get("open") is None else "stock"
    return None


def bucket_of(message: dict, tf_minutes: int) -> int | None:
    raw = message.get("recorded_at") or message.get("timestamp")
    if not raw:
        return None
    try:
        ts = datetime.fromisoformat(str(raw).replace("Z", "+00:00"))
    except ValueError:
        return None
    return int(ts.timestamp() // (tf_minutes * 60))


class NewBarDetector:
    """Nhớ khung thời gian mới nhất đã thấy của từng loại tài sản, báo khi sang khung mới."""

    def __init__(self, tf_minutes: int, on_new_bar: Callable[[str], None]):
        self.tf_minutes = tf_minutes
        self.on_new_bar = on_new_bar
        self.latest: dict[str, int] = {}

    def handle(self, body: bytes):
        try:
            message = json.loads(body)
        except (ValueError, UnicodeDecodeError):
            return
        asset = asset_of(message)
        bucket = bucket_of(message, self.tf_minutes)
        if asset is None or bucket is None:
            return
        if bucket > self.latest.get(asset, -1):
            self.latest[asset] = bucket
            self.on_new_bar(asset)


async def consume(url: str, queue_name: str, detector: NewBarDetector):
    """Đọc queue mãi mãi, tự kết nối lại khi lỗi. Queue do Data_Collector khai báo -> chỉ kiểm tra (passive)."""
    while True:
        try:
            connection = await aio_pika.connect_robust(url)
            async with connection:
                channel = await connection.channel()
                await channel.set_qos(prefetch_count=500)
                queue = await channel.declare_queue(queue_name, passive=True)
                log.info("👂 Đang đọc queue %s làm tín hiệu nến mới", queue_name)
                async with queue.iterator(no_ack=True) as messages:
                    async for message in messages:
                        detector.handle(message.body)
        except asyncio.CancelledError:
            raise
        except Exception as e:  # noqa: BLE001 - mọi lỗi kết nối / queue chưa có: chờ rồi thử lại
            log.warning("RabbitMQ lỗi (%s), thử lại sau %ds", e, RECONNECT_DELAY_SECONDS)
            await asyncio.sleep(RECONNECT_DELAY_SECONDS)
