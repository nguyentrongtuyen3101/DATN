package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type systemStatsRepository struct{ pool *pgxpool.Pool }

// NewSystemStatsRepository trả về implementation của domain.SystemStatsRepository dùng Postgres.
func NewSystemStatsRepository(pool *pgxpool.Pool) domain.SystemStatsRepository {
	return &systemStatsRepository{pool: pool}
}

func (r *systemStatsRepository) DataStats(ctx context.Context) (domain.DataStats, error) {
	var s domain.DataStats

	rows, err := r.pool.Query(ctx, `
		SELECT asset_type, count(*)::int, (count(*) FILTER (WHERE is_tracked))::int
		FROM symbols WHERE is_active GROUP BY asset_type ORDER BY asset_type`)
	if err != nil {
		return s, fmt.Errorf("lỗi đếm symbol: %w", err)
	}
	for rows.Next() {
		var c domain.SymbolCount
		if err := rows.Scan(&c.AssetType, &c.Active, &c.Tracked); err != nil {
			rows.Close()
			return s, fmt.Errorf("lỗi scan số symbol: %w", err)
		}
		s.Symbols = append(s.Symbols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, err
	}

	// Đều đi theo index (prices.ingested_at, predictions.created_at quét ít dòng gần đây)
	err = r.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM prices WHERE ingested_at > now() - interval '1 minute'),
			(SELECT max(ingested_at) FROM prices),
			(SELECT count(*) FROM predictions WHERE created_at > now() - interval '1 hour'),
			pg_database_size(current_database())`,
	).Scan(&s.TicksLastMinute, &s.LatestTickAt, &s.PredictionsLastH, &s.DatabaseBytes)
	if err != nil {
		return s, fmt.Errorf("lỗi đọc số liệu dữ liệu: %w", err)
	}
	return s, nil
}
