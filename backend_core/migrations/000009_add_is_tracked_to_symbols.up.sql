-- Mã đang được Data_Collector lấy giá định kỳ (watchlist: VN30, toàn bộ chỉ số, top coin theo khối lượng).
-- Danh mục chứa mọi mã niêm yết; cờ này cho frontend biết mã nào có dữ liệu giá cập nhật.
ALTER TABLE symbols ADD COLUMN is_tracked BOOLEAN NOT NULL DEFAULT false;
