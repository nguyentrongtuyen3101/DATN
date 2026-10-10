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
	// DO UPDATE thay vì DO NOTHING: nến phút đang hình thành được Data_Collector gửi lại
	// nhiều lần với cùng recorded_at, bản sau luôn mới hơn nên ghi đè.
	query := `
		INSERT INTO prices (id, symbol_id, price, open_price, high_price, low_price, volume, source, recorded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (symbol_id, recorded_at) DO UPDATE SET
			price = EXCLUDED.price,
			open_price = EXCLUDED.open_price,
			high_price = EXCLUDED.high_price,
			low_price = EXCLUDED.low_price,
			volume = EXCLUDED.volume,
			source = EXCLUDED.source,
			ingested_at = now()`

	_, err := r.pool.Exec(ctx, query, p.ID, p.SymbolID, p.Price, p.Open, p.High, p.Low, p.Volume, p.Source, p.RecordedAt)
	if err != nil {
		return fmt.Errorf("lỗi insert price cho symbol_id %s: %w", p.SymbolID, err)
	}

	return nil
}

func (r *priceRepository) FindLatest(ctx context.Context, symbolID string) (*domain.Price, error) {
	query := `
		SELECT id, symbol_id, price, open_price, high_price, low_price, COALESCE(volume, 0), source, recorded_at
		FROM prices
		WHERE symbol_id = $1
		ORDER BY recorded_at DESC
		LIMIT 1`

	var p domain.Price
	err := r.pool.QueryRow(ctx, query, symbolID).Scan(
		&p.ID, &p.SymbolID, &p.Price, &p.Open, &p.High, &p.Low, &p.Volume, &p.Source, &p.RecordedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("chưa có price nào cho symbol_id %s: %w", symbolID, domain.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi query latest price: %w", err)
	}

	return &p, nil
}
