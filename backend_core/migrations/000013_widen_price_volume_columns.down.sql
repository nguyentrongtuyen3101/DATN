-- Thu hẹp lại có thể lỗi nếu đã có giá trị vượt NUMERIC(18,6) (khối lượng memecoin) - xoá các dòng đó trước.
ALTER TABLE predictions ALTER COLUMN predicted_price TYPE NUMERIC(18, 6);

ALTER TABLE candles
    ALTER COLUMN open_price TYPE NUMERIC(18, 6),
    ALTER COLUMN high_price TYPE NUMERIC(18, 6),
    ALTER COLUMN low_price TYPE NUMERIC(18, 6),
    ALTER COLUMN close_price TYPE NUMERIC(18, 6),
    ALTER COLUMN volume TYPE NUMERIC(18, 6);

ALTER TABLE prices
    ALTER COLUMN price TYPE NUMERIC(18, 6),
    ALTER COLUMN open_price TYPE NUMERIC(18, 6),
    ALTER COLUMN high_price TYPE NUMERIC(18, 6),
    ALTER COLUMN low_price TYPE NUMERIC(18, 6),
    ALTER COLUMN volume TYPE NUMERIC(18, 6);
