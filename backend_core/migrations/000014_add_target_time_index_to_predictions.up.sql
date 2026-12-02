-- Tín hiệu AI trang chủ lọc dự đoán còn hiệu lực (target_time > now) trên mọi mã
CREATE INDEX IF NOT EXISTS idx_predictions_target_time ON predictions (target_time);
