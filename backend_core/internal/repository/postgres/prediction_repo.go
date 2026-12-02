package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type predictionRepository struct{ pool *pgxpool.Pool }

// NewPredictionRepository trả về implementation của domain.PredictionRepository dùng Postgres.
func NewPredictionRepository(pool *pgxpool.Pool) domain.PredictionRepository {
	return &predictionRepository{pool: pool}
}

func (r *predictionRepository) FindRecent(ctx context.Context, symbolID string, since time.Time) ([]domain.Prediction, error) {
	// DISTINCT ON: mỗi thời điểm 1 dự đoán - của lần ghi gần nhất (index (symbol_id, target_time DESC))
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (target_time)
			id, symbol_id, model_name, target_time, predicted_price::float8, confidence::float8, created_at,
			base_price::float8, lower_price::float8, upper_price::float8, explanation
		FROM predictions
		WHERE symbol_id = $1 AND target_time >= $2
		ORDER BY target_time, created_at DESC`,
		symbolID, since)
	if err != nil {
		return nil, fmt.Errorf("lỗi query predictions: %w", err)
	}
	defer rows.Close()

	var out []domain.Prediction
	for rows.Next() {
		var p domain.Prediction
		var explanation []byte
		if err := rows.Scan(&p.ID, &p.SymbolID, &p.ModelName, &p.TargetTime, &p.PredictedPrice, &p.Confidence, &p.CreatedAt,
			&p.BasePrice, &p.LowerPrice, &p.UpperPrice, &explanation); err != nil {
			return nil, fmt.Errorf("lỗi scan prediction: %w", err)
		}
		if err := decodeExplanation(explanation, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *predictionRepository) TopSignals(ctx context.Context, now, createdSince time.Time, limit int) ([]domain.PredictionSignal, error) {
	rows, err := r.pool.Query(ctx, `
		WITH latest AS (
			SELECT DISTINCT ON (symbol_id)
				id, symbol_id, model_name, target_time, predicted_price::float8 AS predicted_price,
				confidence::float8 AS confidence, created_at, base_price::float8 AS base_price,
				lower_price::float8 AS lower_price, upper_price::float8 AS upper_price, explanation
			FROM predictions
			WHERE target_time > $1 AND created_at > $2
			ORDER BY symbol_id, created_at DESC, target_time DESC
		)
		SELECT s.id, s.ticker, s.name, s.asset_type, COALESCE(s.exchange, ''), s.is_active, s.is_tracked, s.volume_rank,
			l.id, l.symbol_id, l.model_name, l.target_time, l.predicted_price, l.confidence, l.created_at,
			l.base_price, l.lower_price, l.upper_price, l.explanation,
			lp.price, r.level
		FROM latest l
		JOIN symbols s ON s.id = l.symbol_id AND s.is_active
		LEFT JOIN symbol_risk r ON r.symbol_id = l.symbol_id
		JOIN LATERAL (
			SELECT price::float8 AS price FROM prices
			WHERE symbol_id = l.symbol_id
			ORDER BY recorded_at DESC
			LIMIT 1
		) lp ON lp.price > 0
		ORDER BY abs(l.predicted_price / lp.price - 1) DESC, s.ticker
		LIMIT $3`,
		now, createdSince, limit)
	if err != nil {
		return nil, fmt.Errorf("lỗi query top predictions: %w", err)
	}
	defer rows.Close()

	var out []domain.PredictionSignal
	for rows.Next() {
		var sig domain.PredictionSignal
		var explanation []byte
		s, p := &sig.Symbol, &sig.Prediction
		if err := rows.Scan(&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive, &s.IsTracked, &s.VolumeRank,
			&p.ID, &p.SymbolID, &p.ModelName, &p.TargetTime, &p.PredictedPrice, &p.Confidence, &p.CreatedAt,
			&p.BasePrice, &p.LowerPrice, &p.UpperPrice, &explanation,
			&sig.CurrentPrice, &sig.RiskLevel); err != nil {
			return nil, fmt.Errorf("lỗi scan prediction signal: %w", err)
		}
		if err := decodeExplanation(explanation, p); err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
	return out, rows.Err()
}

func (r *predictionRepository) Accuracy(ctx context.Context, symbolID string, from, to time.Time) (*domain.PredictionAccuracy, error) {
	// Giá thật tại thời điểm dự đoán = giá của nến 1 phút cuối cùng mở trước target_time (đóng đúng lúc đó);
	// không có giá trong 1 giờ trước đó (mất dữ liệu) thì bỏ qua dự đoán đó
	var a domain.PredictionAccuracy
	err := r.pool.QueryRow(ctx, `
		WITH p AS (
			SELECT DISTINCT ON (target_time)
				target_time, predicted_price::float8 AS pred, base_price::float8 AS base,
				lower_price::float8 AS lo, upper_price::float8 AS hi
			FROM predictions
			WHERE symbol_id = $1 AND target_time > $2 AND target_time <= $3 AND base_price IS NOT NULL
			ORDER BY target_time, created_at DESC
		), e AS (
			SELECT p.*, a.price AS actual
			FROM p
			JOIN LATERAL (
				SELECT price::float8 AS price FROM prices
				WHERE symbol_id = $1 AND recorded_at < p.target_time AND recorded_at >= p.target_time - interval '1 hour'
				ORDER BY recorded_at DESC
				LIMIT 1
			) a ON a.price > 0
		)
		SELECT count(*),
			count(*) FILTER (WHERE actual <> base),
			count(*) FILTER (WHERE actual <> base AND sign(pred - base) = sign(actual - base)),
			avg(abs(pred / actual - 1)) * 100,
			avg(abs(base / actual - 1)) * 100,
			count(*) FILTER (WHERE lo IS NOT NULL),
			count(*) FILTER (WHERE lo IS NOT NULL AND actual BETWEEN lo AND hi)
		FROM e`, symbolID, from, to).Scan(
		&a.Evaluated, &a.Moved, &a.DirectionHits, &a.MeanAbsErrPct, &a.NaiveAbsErrPct, &a.WithInterval, &a.InInterval,
	)
	if err != nil {
		return nil, fmt.Errorf("lỗi query độ chính xác dự đoán: %w", err)
	}
	return &a, nil
}

// decodeExplanation: cột explanation (JSONB, NULL với dự đoán cũ) -> p.Explanation.
func decodeExplanation(raw []byte, p *domain.Prediction) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, &p.Explanation); err != nil {
		return fmt.Errorf("lỗi đọc explanation của prediction %s: %w", p.ID, err)
	}
	return nil
}
