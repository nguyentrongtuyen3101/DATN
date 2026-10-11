package postgres

import (
	"context"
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
			id, symbol_id, model_name, target_time, predicted_price::float8, confidence::float8, created_at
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
		if err := rows.Scan(&p.ID, &p.SymbolID, &p.ModelName, &p.TargetTime, &p.PredictedPrice, &p.Confidence, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("lỗi scan prediction: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
