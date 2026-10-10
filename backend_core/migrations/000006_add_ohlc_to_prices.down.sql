ALTER TABLE prices
    DROP COLUMN IF EXISTS open_price,
    DROP COLUMN IF EXISTS high_price,
    DROP COLUMN IF EXISTS low_price;
