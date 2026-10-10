-- Thời điểm backend ghi (hoặc cập nhật) tick, dùng để job gộp nến chỉ tính lại các khung có dữ liệu mới.
-- Khác recorded_at (thời điểm của giá): SSI bù cả ngày hoặc message tồn trong queue có recorded_at cũ nhưng ingested_at mới.
ALTER TABLE prices ADD COLUMN ingested_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX idx_prices_ingested_at ON prices (ingested_at);
