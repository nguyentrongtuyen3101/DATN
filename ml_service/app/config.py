from dataclasses import dataclass

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    """Cấu hình đọc từ biến môi trường / file .env (tên biến = tên trường viết hoa)."""

    model_config = SettingsConfigDict(env_file=".env", extra="ignore")

    database_url: str
    rabbitmq_url: str = ""
    rabbitmq_queue: str = "ml-service-queue"
    models_dir: str = "models"
    train_cron: str = "0 2 * * *"
    train_on_startup: bool = True
    predict_cron: str = "1-59/5 * * * *"
    predict_delay_seconds: int = 75
    lookback_days: int = 90
    # Bù dự đoán bị thiếu (service / Docker ngừng, nghẽn) trong chừng này giờ gần đây, chạy theo BACKFILL_CRON
    backfill_hours: int = 7 * 24
    backfill_cron: str = "*/30 * * * *"
    xgb_n_jobs: int = 2
    timezone: str = "Asia/Ho_Chi_Minh"
    # Ít hơn chừng này dòng (mẫu train) thì không train - mô hình học trên quá ít dữ liệu chỉ ra nhiễu
    min_train_rows: int = 2000


@dataclass(frozen=True)
class AssetConfig:
    """Cấu hình mô hình của 1 loại tài sản - mỗi loại 1 mô hình (hành vi giá khác hẳn nhau)."""

    asset_type: str
    calendar: str  # "24/7" (crypto) | "vn" (phiên giao dịch chứng khoán VN)
    horizon: int  # dự đoán % thay đổi giá sau chừng này nến
    use_volume: bool  # volume nến chỉ số là khối lượng LŨY KẾ trong ngày -> không dùng làm đặc trưng
    min_bars: int  # mã có ít nến hơn bị bỏ khi train
    min_median_value: float  # giá trị giao dịch (giá x khối lượng) trung vị / nến tối thiểu, 0 = không lọc
    min_price: float = 0.0  # giá quá nhỏ: cột NUMERIC(18,6) làm tròn mất độ chính xác -> % thay đổi sai
    timeframe: str = "5m"
    tf_minutes: int = 5
    # Cả thị trường thiếu quá chừng này nến liền nhau (collector tắt) = đứt đoạn; nến thiếu riêng 1 mã (không có
    # lệnh khớp) đã được điền ở features.fill_missing_bars
    max_gap_bars: int = 3
    max_stale_bars: int = 3  # nến cuối cũ hơn chừng này nến thì không dự đoán mã đó

    @property
    def horizon_minutes(self) -> int:
        return self.horizon * self.tf_minutes


# Phiên ATC 14:30 - 14:45 không khớp lệnh liên tục: cả thị trường không có nến 14:30, 14:35, 14:40
# -> nến 14:25 và nến ATC 14:45 cách nhau 4 nến theo lịch, vẫn là 1 đoạn liền mạch
VN_MAX_GAP_BARS = 4

ASSETS: dict[str, AssetConfig] = {
    # Crypto: 24/7, dự đoán 1 giờ tới (12 nến 5 phút). Lọc coin thanh khoản quá thấp (< 1.000 USDT / nến)
    "crypto": AssetConfig(
        asset_type="crypto",
        calendar="24/7",
        horizon=12,
        use_volume=True,
        min_bars=300,
        min_median_value=1_000,
        min_price=0.01,
    ),
    # Cổ phiếu: theo phiên, dự đoán 30 phút giao dịch tới (6 nến). Lọc mã < 50 triệu VND / nến
    "stock": AssetConfig(
        asset_type="stock",
        calendar="vn",
        horizon=6,
        use_volume=True,
        min_bars=150,
        min_median_value=50_000_000,
        max_gap_bars=VN_MAX_GAP_BARS,
    ),
    # Chỉ số: theo phiên, 30 phút giao dịch tới, không dùng volume
    "index": AssetConfig(
        asset_type="index",
        calendar="vn",
        horizon=6,
        use_volume=False,
        min_bars=150,
        min_median_value=0,
        max_gap_bars=VN_MAX_GAP_BARS,
    ),
}
