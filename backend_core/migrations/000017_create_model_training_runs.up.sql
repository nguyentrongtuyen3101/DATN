-- Lịch sử mọi lần train của ML service (kể cả lần không thay mô hình / thiếu dữ liệu / lỗi): trang quản trị
-- theo dõi kết quả có tốt dần lên khi dữ liệu tăng không
CREATE TABLE model_training_runs (
    id BIGSERIAL PRIMARY KEY,
    asset VARCHAR(10) NOT NULL,
    status VARCHAR(20) NOT NULL CHECK (status IN ('promoted', 'kept_old', 'not_enough_data', 'failed')),
    model_name VARCHAR(80),
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    metrics JSONB,
    data JSONB,
    message TEXT
);

CREATE INDEX idx_model_training_runs_asset_time ON model_training_runs (asset, finished_at DESC);
