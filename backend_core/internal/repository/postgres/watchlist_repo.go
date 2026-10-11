package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type watchlistRepository struct{ pool *pgxpool.Pool }

// NewWatchlistRepository trả về implementation của domain.WatchlistRepository dùng Postgres.
func NewWatchlistRepository(pool *pgxpool.Pool) domain.WatchlistRepository {
	return &watchlistRepository{pool: pool}
}

func (r *watchlistRepository) List(ctx context.Context, principalID string) ([]domain.Symbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.id, s.ticker, s.name, s.asset_type, COALESCE(s.exchange, ''), s.is_active, s.is_tracked, s.volume_rank
		FROM watchlist_items w
		JOIN symbols s ON s.id = w.symbol_id
		WHERE w.principal_id = $1
		ORDER BY w.created_at, s.ticker`, principalID)
	if err != nil {
		return nil, fmt.Errorf("lỗi query watchlist: %w", err)
	}
	defer rows.Close()

	var symbols []domain.Symbol
	for rows.Next() {
		var s domain.Symbol
		if err := rows.Scan(&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive, &s.IsTracked, &s.VolumeRank); err != nil {
			return nil, fmt.Errorf("lỗi scan watchlist: %w", err)
		}
		symbols = append(symbols, s)
	}
	return symbols, rows.Err()
}

func (r *watchlistRepository) Add(ctx context.Context, principalID, symbolID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO watchlist_items (principal_id, symbol_id) VALUES ($1, $2)
		ON CONFLICT (principal_id, symbol_id) DO NOTHING`, principalID, symbolID)
	if err != nil {
		return fmt.Errorf("lỗi thêm mã vào watchlist: %w", err)
	}
	return nil
}

func (r *watchlistRepository) Remove(ctx context.Context, principalID, symbolID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM watchlist_items WHERE principal_id = $1 AND symbol_id = $2`, principalID, symbolID)
	if err != nil {
		return fmt.Errorf("lỗi xoá mã khỏi watchlist: %w", err)
	}
	return nil
}
