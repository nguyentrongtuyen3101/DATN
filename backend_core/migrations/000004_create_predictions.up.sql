CREATE TABLE predictions (
    id VARCHAR(36) PRIMARY KEY,
    symbol_id VARCHAR(36) NOT NULL,
    model_name VARCHAR(50) NOT NULL,
    target_time TIMESTAMPTZ NOT NULL,
    predicted_price NUMERIC(18,6) NOT NULL,
    confidence NUMERIC(5,4),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_predictions_symbol_target ON predictions (symbol_id, target_time DESC);
