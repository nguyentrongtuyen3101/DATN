ALTER TABLE predictions
    DROP COLUMN IF EXISTS base_price,
    DROP COLUMN IF EXISTS lower_price,
    DROP COLUMN IF EXISTS upper_price,
    DROP COLUMN IF EXISTS explanation;
