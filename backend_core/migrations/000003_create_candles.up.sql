CREATE TABLE candles (
    id VARCHAR(36) PRIMARY KEY,
    symbol_id VARCHAR(36) NOT NULL,
    timeframe VARCHAR(5) NOT NULL,
    open_time TIMESTAMPTZ NOT NULL,
    open_price NUMERIC(18,6) NOT NULL,
    high_price NUMERIC(18,6) NOT NULL,
    low_price NUMERIC(18,6) NOT NULL,
    close_price NUMERIC(18,6) NOT NULL,
    volume NUMERIC(18,6),
    UNIQUE (symbol_id, timeframe, open_time)
);

CREATE INDEX idx_candles_symbol_tf_time ON candles (symbol_id, timeframe, open_time DESC);
