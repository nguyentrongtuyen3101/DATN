-- Lấy giá toàn bộ crypto: memecoin giá rất nhỏ (BTTC ~0.0000004) bị NUMERIC(18,6) làm tròn về 0, và khối lượng
-- ngày (PEPE ~1.85e12 coin) vượt 10^12 -> gộp nến 1d lỗi "numeric field overflow" cho MỌI mã.
-- Giá: 18 chữ số phần nguyên + 12 chữ số thập phân; khối lượng: 30 + 8.
ALTER TABLE prices
    ALTER COLUMN price TYPE NUMERIC(30, 12),
    ALTER COLUMN open_price TYPE NUMERIC(30, 12),
    ALTER COLUMN high_price TYPE NUMERIC(30, 12),
    ALTER COLUMN low_price TYPE NUMERIC(30, 12),
    ALTER COLUMN volume TYPE NUMERIC(38, 8);

ALTER TABLE candles
    ALTER COLUMN open_price TYPE NUMERIC(30, 12),
    ALTER COLUMN high_price TYPE NUMERIC(30, 12),
    ALTER COLUMN low_price TYPE NUMERIC(30, 12),
    ALTER COLUMN close_price TYPE NUMERIC(30, 12),
    ALTER COLUMN volume TYPE NUMERIC(38, 8);

ALTER TABLE predictions
    ALTER COLUMN predicted_price TYPE NUMERIC(30, 12);
