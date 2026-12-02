-- Chỉ số rủi ro từng mã (tính lại định kỳ từ nến 1 giờ 30 ngày gần nhất)
CREATE TABLE symbol_risk (
    symbol_id   VARCHAR(36) PRIMARY KEY REFERENCES symbols(id) ON DELETE CASCADE,
    benchmark   VARCHAR(20) NOT NULL,
    volatility  DOUBLE PRECISION,
    max_drawdown DOUBLE PRECISION,
    beta        DOUBLE PRECISION,
    correlation DOUBLE PRECISION,
    level       VARCHAR(10) CHECK (level IN ('low', 'medium', 'high')),
    samples     INTEGER NOT NULL,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
