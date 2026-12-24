"""
ML Prediction Service (FastAPI).

    uvicorn app.main:app --port 8000

- Khởi động: loại tài sản nào chưa có mô hình thì train nền (TRAIN_ON_STARTUP).
- Train lại hằng ngày theo TRAIN_CRON; train tay: POST /train/{loại} hoặc python -m app.train.
- Dự đoán: mỗi khi có nến 5 phút mới (tín hiệu RabbitMQ), hoặc theo PREDICT_CRON nếu không cấu hình RabbitMQ.
- Bù dự đoán thiếu (service / Docker ngừng, nghẽn): theo BACKFILL_CRON và 1 lần sau khi khởi động; bù tay:
  POST /backfill/{loại} hoặc python -m app.backfill.
"""

import asyncio
import logging
import threading
from contextlib import asynccontextmanager

from apscheduler.schedulers.asyncio import AsyncIOScheduler
from apscheduler.triggers.cron import CronTrigger
from fastapi import FastAPI, HTTPException

from .backfill import backfill_asset
from .config import ASSETS, Settings
from .model import ModelRegistry
from .predict import predict_asset
from .train import train_and_record
from .trigger import NewBarDetector, consume

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s")
log = logging.getLogger("ml_service")

settings = Settings()
registry = ModelRegistry(settings.models_dir)
# Mỗi loại tài sản 1 khoá: không train / dự đoán chồng nhau cho cùng 1 loại
locks = {asset: threading.Lock() for asset in ASSETS}
pending_predictions: set[str] = set()
# Backfill khoá riêng: không chặn lượt dự đoán thường (bỏ lượt thường sẽ lại sinh khoảng trống mới)
backfill_lock = threading.Lock()
# Nến đã thử bù mà không dự đoán được (thiếu dữ liệu khởi động đặc trưng): không đọc lại ở lượt sau
backfill_skip: dict[str, set[int]] = {asset: set() for asset in ASSETS}
# Chờ sau khi khởi động rồi mới bù: backend còn đang xả hàng đợi tick dồn lúc ngừng, nến chưa gộp đủ
BACKFILL_STARTUP_DELAY_SECONDS = 15 * 60
# Giữ tham chiếu tới task nền (asyncio chỉ giữ tham chiếu yếu, task có thể bị dọn giữa chừng)
background_tasks: set[asyncio.Task] = set()


def spawn(coro) -> asyncio.Task:
    task = asyncio.get_running_loop().create_task(coro)
    background_tasks.add(task)
    task.add_done_callback(background_tasks.discard)
    return task


def run_train(asset: str, force: bool = False) -> dict | None:
    with locks[asset]:
        try:
            meta = train_and_record(asset, settings, force=force)
            if meta is not None:
                log.info("[%s] Train xong %s (dir_acc %.3f)", asset, meta["model_name"], meta["metrics"]["dir_acc"])
            return meta
        except Exception:  # noqa: BLE001 - job nền: ghi log, không làm sập service
            log.exception("[%s] Train lỗi", asset)
        return None


def run_predict(asset: str) -> int:
    # Đang train thì bỏ lượt (lượt sau dùng luôn mô hình mới) thay vì xếp hàng chờ vài phút
    if not locks[asset].acquire(blocking=False):
        log.info("[%s] Đang train, bỏ qua lượt dự đoán này", asset)
        return 0
    try:
        return len(predict_asset(asset, settings))
    except Exception:  # noqa: BLE001
        log.exception("[%s] Dự đoán lỗi", asset)
        return 0
    finally:
        locks[asset].release()


def run_backfill(asset: str) -> int:
    if not backfill_lock.acquire(blocking=False):
        log.info("[%s] Đang backfill, bỏ qua lượt này", asset)
        return 0
    try:
        return len(backfill_asset(asset, settings, skip=backfill_skip[asset]))
    except Exception:  # noqa: BLE001
        log.exception("[%s] Backfill lỗi", asset)
        return 0
    finally:
        backfill_lock.release()


async def backfill_all():
    for asset in ASSETS:
        await asyncio.to_thread(run_backfill, asset)


async def predict_job(asset: str):
    await asyncio.to_thread(run_predict, asset)


async def train_all():
    for asset in ASSETS:
        await asyncio.to_thread(run_train, asset)


def schedule_prediction(asset: str):
    """Có nến mới: chờ backend gộp nến xong rồi dự đoán; nhiều tín hiệu trong lúc chờ chỉ chạy 1 lần."""
    if asset in pending_predictions:
        return
    pending_predictions.add(asset)

    async def run():
        await asyncio.sleep(settings.predict_delay_seconds)
        pending_predictions.discard(asset)
        await predict_job(asset)

    spawn(run())


@asynccontextmanager
async def lifespan(_: FastAPI):
    scheduler = AsyncIOScheduler(timezone=settings.timezone)
    scheduler.add_job(train_all, CronTrigger.from_crontab(settings.train_cron, timezone=settings.timezone))
    scheduler.add_job(backfill_all, CronTrigger.from_crontab(settings.backfill_cron, timezone=settings.timezone))

    consumer = None
    if settings.rabbitmq_url:
        detector = NewBarDetector(ASSETS["crypto"].tf_minutes, schedule_prediction)
        consumer = spawn(consume(settings.rabbitmq_url, settings.rabbitmq_queue, detector))
    else:
        for asset in ASSETS:
            scheduler.add_job(
                predict_job, CronTrigger.from_crontab(settings.predict_cron, timezone=settings.timezone), args=[asset]
            )
    scheduler.start()

    if settings.train_on_startup:
        missing = [a for a in ASSETS if registry.current_meta(a) is None]
        if missing:
            log.info("Chưa có mô hình cho %s -> train nền", ", ".join(missing))

            async def train_missing():
                for asset in missing:
                    await asyncio.to_thread(run_train, asset)

            spawn(train_missing())

    async def backfill_after_startup():
        await asyncio.sleep(BACKFILL_STARTUP_DELAY_SECONDS)
        await backfill_all()

    spawn(backfill_after_startup())

    yield

    scheduler.shutdown(wait=False)
    if consumer:
        consumer.cancel()


app = FastAPI(title="OrcaVision ML Prediction Service", lifespan=lifespan)


def _check_asset(asset: str):
    if asset not in ASSETS:
        raise HTTPException(status_code=404, detail=f"Loại tài sản phải là một trong {list(ASSETS)}")


@app.get("/health")
def health():
    return {"status": "UP", "models": {a: (registry.current_meta(a) or {}).get("model_name") for a in ASSETS}}


@app.get("/models")
def models():
    """Mô hình đang dùng của từng loại + chỉ số walk-forward."""
    out = {}
    for asset in ASSETS:
        meta = registry.current_meta(asset)
        out[asset] = None if meta is None else {
            **{k: meta[k] for k in ("model_name", "trained_at", "data", "metrics", "beats_naive", "feature_importance")},
            "horizon": meta["config"]["horizon"],
            "timeframe": meta["config"]["timeframe"],
            "folds": [{k: f.get(k) for k in ("fold", "dir_acc", "dir_baseline", "skill", "coverage", "n")} for f in meta.get("folds", [])],
        }
    return out


@app.post("/train/{asset}", status_code=202)
async def train(asset: str, force: bool = False):
    """Train nền ngay (không chặn request - train có thể mất vài phút)."""
    _check_asset(asset)
    if locks[asset].locked():
        raise HTTPException(status_code=409, detail=f"{asset} đang train / dự đoán")
    spawn(asyncio.to_thread(run_train, asset, force))
    return {"status": "training", "asset": asset}


@app.post("/predict/{asset}")
async def predict(asset: str):
    _check_asset(asset)
    count = await asyncio.to_thread(run_predict, asset)
    return {"asset": asset, "predictions": count}


@app.post("/backfill/{asset}")
async def backfill(asset: str):
    """Bù ngay dự đoán bị thiếu (BACKFILL_HOURS giờ gần đây) bằng mô hình đang chạy ở từng thời điểm."""
    _check_asset(asset)
    count = await asyncio.to_thread(run_backfill, asset)
    return {"asset": asset, "predictions": count}
