package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type retentionRepository struct{ pool *pgxpool.Pool }

// NewRetentionRepository trả về implementation của domain.RetentionRepository dùng Postgres.
func NewRetentionRepository(pool *pgxpool.Pool) domain.RetentionRepository {
	return &retentionRepository{pool: pool}
}

// ListSymbolIDs lấy mọi mã, kể cả mã đã ngừng - dữ liệu cũ của chúng cũng phải được dọn.
func (r *retentionRepository) ListSymbolIDs(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM symbols`)
	if err != nil {
		return nil, fmt.Errorf("lỗi query danh sách symbol: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("lỗi scan symbol id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *retentionRepository) DeletePricesBefore(ctx context.Context, symbolID string, before time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM prices WHERE symbol_id = $1 AND recorded_at < $2`, symbolID, before)
	if err != nil {
		return 0, fmt.Errorf("lỗi xoá tick cũ của symbol %s: %w", symbolID, err)
	}
	return tag.RowsAffected(), nil
}

func (r *retentionRepository) DeleteCandlesBefore(ctx context.Context, symbolID, timeframe string, before time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM candles WHERE symbol_id = $1 AND timeframe = $2 AND open_time < $3`, symbolID, timeframe, before)
	if err != nil {
		return 0, fmt.Errorf("lỗi xoá nến %s cũ của symbol %s: %w", timeframe, symbolID, err)
	}
	return tag.RowsAffected(), nil
}
