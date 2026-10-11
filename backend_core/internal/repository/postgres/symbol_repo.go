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
		SELECT id, ticker, name, asset_type, COALESCE(exchange, ''), is_active, is_tracked, volume_rank
		FROM symbols
		WHERE ticker = $1`

	var s domain.Symbol
	err := r.pool.QueryRow(ctx, query, ticker).Scan(
		&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive, &s.IsTracked, &s.VolumeRank,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("symbol %s không tồn tại: %w", ticker, domain.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi query symbol %s: %w", ticker, err)
	}

	return &s, nil
}

func (r *symbolRepository) FindAllActive(ctx context.Context) ([]domain.Symbol, error) {
	query := `
		SELECT id, ticker, name, asset_type, COALESCE(exchange, ''), is_active, is_tracked, volume_rank
		FROM symbols
		WHERE is_active = true
		ORDER BY volume_rank NULLS LAST, ticker`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("lỗi query active symbols: %w", err)
	}
	defer rows.Close()

	var symbols []domain.Symbol
	for rows.Next() {
		var s domain.Symbol
		if err := rows.Scan(&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive, &s.IsTracked, &s.VolumeRank); err != nil {
			return nil, fmt.Errorf("lỗi scan symbol: %w", err)
		}
		symbols = append(symbols, s)
	}

	return symbols, rows.Err()
}

func (r *symbolRepository) Create(ctx context.Context, s *domain.Symbol) error {
	query := `
		INSERT INTO symbols (id, ticker, name, asset_type, exchange, is_active, is_tracked, volume_rank)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.pool.Exec(ctx, query, s.ID, s.Ticker, s.Name, s.AssetType, s.Exchange, s.IsActive, s.IsTracked, s.VolumeRank)
	if err != nil {
		return fmt.Errorf("lỗi insert symbol %s: %w", s.Ticker, err)
	}

	return nil
}

func (r *symbolRepository) CountActive(ctx context.Context, assetType string) (int64, error) {
	var n int64
	err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM symbols WHERE asset_type = $1 AND is_active`, assetType,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("lỗi đếm symbol %s đang hoạt động: %w", assetType, err)
	}
	return n, nil
}

func (r *symbolRepository) SyncBatch(ctx context.Context, symbols []domain.Symbol, deactivateAssetType string) (domain.SymbolSyncResult, error) {
	var result domain.SymbolSyncResult

	tickers := make([]string, len(symbols))
	names := make([]string, len(symbols))
	assetTypes := make([]string, len(symbols))
	exchanges := make([]string, len(symbols))
	tracked := make([]bool, len(symbols))
	ranks := make([]*int32, len(symbols)) // nil -> NULL trong mảng
	for i, s := range symbols {
		tickers[i], names[i], assetTypes[i], exchanges[i], tracked[i] = s.Ticker, s.Name, s.AssetType, s.Exchange, s.IsTracked
		ranks[i] = s.VolumeRank
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return result, fmt.Errorf("lỗi mở transaction đồng bộ symbol: %w", err)
	}
	defer tx.Rollback(ctx) // không làm gì nếu đã Commit

	// 1 câu cho cả lô (unnest các mảng thành bảng) thay vì 2 câu / mã.
	// Mã đã có: giữ nguyên id (prices / candles đang tham chiếu), cập nhật thông tin và bật lại.
	// Mã gửi lên không có sàn = đăng ký bù khi nguồn thiếu thông tin (vd mã watchlist không có trong danh sách
	// SSI) -> giữ tên + sàn đang có, không ghi đè bằng tên tạm (= mã) và sàn trống.
	tag, err := tx.Exec(ctx, `
		INSERT INTO symbols (id, ticker, name, asset_type, exchange, is_active, is_tracked, volume_rank)
		SELECT gen_random_uuid()::text, t.ticker, t.name, t.asset_type, NULLIF(t.exchange, ''), true, t.tracked, t.rank
		FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::bool[], $6::int[])
			AS t(ticker, name, asset_type, exchange, tracked, rank)
		ON CONFLICT (ticker) DO UPDATE SET
			name = CASE WHEN EXCLUDED.exchange IS NULL THEN symbols.name ELSE EXCLUDED.name END,
			asset_type = EXCLUDED.asset_type,
			exchange = COALESCE(EXCLUDED.exchange, symbols.exchange),
			is_active = true,
			is_tracked = EXCLUDED.is_tracked,
			-- Lô không kèm hạng (nguồn lỗi lấy khối lượng) -> giữ hạng cũ
			volume_rank = COALESCE(EXCLUDED.volume_rank, symbols.volume_rank)`,
		tickers, names, assetTypes, exchanges, tracked, ranks)
	if err != nil {
		return result, fmt.Errorf("lỗi upsert lô %d symbol: %w", len(symbols), err)
	}
	result.Upserted = tag.RowsAffected()

	if deactivateAssetType != "" {
		tag, err = tx.Exec(ctx, `
			UPDATE symbols SET is_active = false, is_tracked = false, volume_rank = NULL
			WHERE asset_type = $1 AND is_active AND NOT (ticker = ANY($2::text[]))`,
			deactivateAssetType, tickers)
		if err != nil {
			return result, fmt.Errorf("lỗi đánh dấu ngừng symbol %s: %w", deactivateAssetType, err)
		}
		result.Deactivated = tag.RowsAffected()
	}

	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("lỗi commit đồng bộ symbol: %w", err)
	}
	return result, nil
}

func (r *symbolRepository) TopByTradingValue(ctx context.Context, assetType string, limit int) ([]domain.Symbol, error) {
	// Phiên gần nhất = nến ngày mới nhất của loại tài sản này (cuối tuần / ngày lễ vẫn ra phiên trước đó)
	rows, err := r.pool.Query(ctx, `
		WITH latest AS (
			SELECT max(c.open_time) AS day
			FROM candles c JOIN symbols s ON s.id = c.symbol_id
			WHERE s.asset_type = $1 AND c.timeframe = '1d' AND c.open_time > now() - interval '7 days'
		)
		SELECT s.id, s.ticker, s.name, s.asset_type, COALESCE(s.exchange, ''), s.is_active, s.is_tracked, s.volume_rank
		FROM candles c
		JOIN symbols s ON s.id = c.symbol_id
		JOIN latest ON c.open_time = latest.day
		WHERE s.asset_type = $1 AND s.is_active AND s.is_tracked AND c.timeframe = '1d'
		ORDER BY c.close_price * COALESCE(c.volume, 0) DESC, s.ticker
		LIMIT $2`, assetType, limit)
	if err != nil {
		return nil, fmt.Errorf("lỗi query top %s theo giá trị giao dịch: %w", assetType, err)
	}
	defer rows.Close()

	var symbols []domain.Symbol
	for rows.Next() {
		var s domain.Symbol
		if err := rows.Scan(&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive, &s.IsTracked, &s.VolumeRank); err != nil {
			return nil, fmt.Errorf("lỗi scan symbol: %w", err)
		}
		symbols = append(symbols, s)
	}
	return symbols, rows.Err()
}
