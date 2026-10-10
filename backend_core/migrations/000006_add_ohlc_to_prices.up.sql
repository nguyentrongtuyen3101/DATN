-- NULL được phép: index chỉ có giá trị điểm, không có OHLC.
ALTER TABLE prices
    ADD COLUMN open_price NUMERIC(18,6),
    ADD COLUMN high_price NUMERIC(18,6),
    ADD COLUMN low_price  NUMERIC(18,6);
