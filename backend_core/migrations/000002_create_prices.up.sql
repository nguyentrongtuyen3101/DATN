CREATE TABLE prices (
    id VARCHAR(36) PRIMARY KEY,
    symbol_id VARCHAR(36) NOT NULL,
    price NUMERIC(18,6) NOT NULL,
    volume NUMERIC(18,6),
    source VARCHAR(50) NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    UNIQUE (symbol_id, recorded_at)
);

CREATE INDEX idx_prices_symbol_time ON prices (symbol_id, recorded_at DESC);
