-- Hạng khối lượng giao dịch 24h trong loại tài sản (1 = lớn nhất), hiện chỉ crypto có (Binance ticker 24h).
-- Frontend dùng để chọn top coin trên trang chủ và sắp xếp danh mục - độc lập với is_tracked (có lấy giá hay không).
ALTER TABLE symbols ADD COLUMN volume_rank INTEGER;
