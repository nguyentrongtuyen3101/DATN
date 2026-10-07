package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type priceRepository struct {
	pool *pgxpool.Pool
}

// NewPriceRepository trả về implementation của domain.PriceRepository dùng Postgres.
func NewPriceRepository(pool *pgxpool.Pool) domain.PriceRepository {
	return &priceRepository{pool: pool}
}

func (r *priceRepository) Save(ctx context.Context, p *domain.Price) error {
	query := `
		INSERT INTO prices (id, symbol_id, price, volume, source, recorded_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (symbol_id, recorded_at) DO NOTHING`

	_, err := r.pool.Exec(ctx, query, p.ID, p.SymbolID, p.Price, p.Volume, p.Source, p.RecordedAt)
	if err != nil {
		return fmt.Errorf("lỗi insert price cho symbol_id %s: %w", p.SymbolID, err)
	}

	return nil
}

func (r *priceRepository) FindLatest(ctx context.Context, symbolID string) (*domain.Price, error) {
	query := `
		SELECT id, symbol_id, price, volume, source, recorded_at
		FROM prices
		WHERE symbol_id = $1
		ORDER BY recorded_at DESC
		LIMIT 1`

	var p domain.Price
	err := r.pool.QueryRow(ctx, query, symbolID).Scan(
		&p.ID, &p.SymbolID, &p.Price, &p.Volume, &p.Source, &p.RecordedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("chưa có price nào cho symbol_id %s: %w", symbolID, err)
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi query latest price: %w", err)
	}

	return &p, nil
}
