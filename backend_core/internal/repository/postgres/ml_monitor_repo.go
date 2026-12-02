package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type mlMonitorRepository struct{ pool *pgxpool.Pool }

// NewMLMonitorRepository trả về implementation của domain.MLMonitorRepository dùng Postgres.
func NewMLMonitorRepository(pool *pgxpool.Pool) domain.MLMonitorRepository {
	return &mlMonitorRepository{pool: pool}
}

func (r *mlMonitorRepository) RecentTrainingRuns(ctx context.Context, perAsset int) ([]domain.ModelTrainingRun, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, asset, status, model_name, started_at, finished_at,
			(metrics->>'dir_acc')::float8, (metrics->>'skill')::float8, (metrics->>'coverage')::float8,
			(data->>'rows')::int, (data->>'symbols')::int, message
		FROM (
			SELECT *, row_number() OVER (PARTITION BY asset ORDER BY finished_at DESC, id DESC) AS rn
			FROM model_training_runs
		) r
		WHERE rn <= $1
		ORDER BY asset, finished_at DESC, id DESC`, perAsset)
	if err != nil {
		return nil, fmt.Errorf("lỗi query lịch sử train: %w", err)
	}
	defer rows.Close()

	var out []domain.ModelTrainingRun
	for rows.Next() {
		var run domain.ModelTrainingRun
		if err := rows.Scan(&run.ID, &run.Asset, &run.Status, &run.ModelName, &run.StartedAt, &run.FinishedAt,
			&run.DirAcc, &run.Skill, &run.Coverage, &run.Rows, &run.Symbols, &run.Message); err != nil {
			return nil, fmt.Errorf("lỗi scan lịch sử train: %w", err)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

func (r *mlMonitorRepository) PredictionActivity(ctx context.Context, since time.Time) ([]domain.PredictionActivity, error) {
	// Lọc theo target_time (có index) thay vì created_at: dự đoán mới tạo luôn nhắm tới thời điểm gần đây
	rows, err := r.pool.Query(ctx, `
		SELECT s.asset_type, max(p.created_at), count(*) FILTER (WHERE p.created_at > $1)
		FROM predictions p
		JOIN symbols s ON s.id = p.symbol_id
		WHERE p.target_time > now() - interval '3 days'
		GROUP BY s.asset_type`, since)
	if err != nil {
		return nil, fmt.Errorf("lỗi query hoạt động dự đoán: %w", err)
	}
	defer rows.Close()

	var out []domain.PredictionActivity
	for rows.Next() {
		var a domain.PredictionActivity
		if err := rows.Scan(&a.AssetType, &a.LastCreatedAt, &a.LastHour); err != nil {
			return nil, fmt.Errorf("lỗi scan hoạt động dự đoán: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
