DROP INDEX IF EXISTS idx_prices_ingested_at;
ALTER TABLE prices DROP COLUMN IF EXISTS ingested_at;
