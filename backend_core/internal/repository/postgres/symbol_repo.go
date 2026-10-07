package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type symbolRepository struct{ pool *pgxpool.Pool }

// NewSymbolRepository trả về implementation của domain.SymbolRepository dùng Postgres.
func NewSymbolRepository(pool *pgxpool.Pool) domain.SymbolRepository {
	return &symbolRepository{pool: pool}
}

func (r *symbolRepository) FindByTicker(ctx context.Context, ticker string) (*domain.Symbol, error) {
	query := `
		SELECT id, ticker, name, asset_type, exchange, is_active
		FROM symbols
		WHERE ticker = $1`

	var s domain.Symbol
	err := r.pool.QueryRow(ctx, query, ticker).Scan(
		&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("symbol %s không tồn tại: %w", ticker, err)
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi query symbol %s: %w", ticker, err)
	}

	return &s, nil
}

func (r *symbolRepository) FindAllActive(ctx context.Context) ([]domain.Symbol, error) {
	query := `
		SELECT id, ticker, name, asset_type, exchange, is_active
		FROM symbols
		WHERE is_active = true`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("lỗi query active symbols: %w", err)
	}
	defer rows.Close()

	var symbols []domain.Symbol
	for rows.Next() {
		var s domain.Symbol
		if err := rows.Scan(&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive); err != nil {
			return nil, fmt.Errorf("lỗi scan symbol: %w", err)
		}
		symbols = append(symbols, s)
	}

	return symbols, rows.Err()
}

func (r *symbolRepository) Create(ctx context.Context, s *domain.Symbol) error {
	query := `
		INSERT INTO symbols (id, ticker, name, asset_type, exchange, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := r.pool.Exec(ctx, query, s.ID, s.Ticker, s.Name, s.AssetType, s.Exchange, s.IsActive)
	if err != nil {
		return fmt.Errorf("lỗi insert symbol %s: %w", s.Ticker, err)
	}

	return nil
}

func (r *symbolRepository) Upsert(ctx context.Context, s *domain.Symbol) error {
	query := `
		INSERT INTO symbols (id, ticker, name, asset_type, exchange, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (ticker) DO UPDATE SET
			name = EXCLUDED.name,
			asset_type = EXCLUDED.asset_type,
			exchange = EXCLUDED.exchange,
			is_active = EXCLUDED.is_active`

	_, err := r.pool.Exec(ctx, query, s.ID, s.Ticker, s.Name, s.AssetType, s.Exchange, s.IsActive)
	if err != nil {
		return fmt.Errorf("lỗi upsert symbol %s: %w", s.Ticker, err)
	}

	return nil
}
