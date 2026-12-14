package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// candleOrigin là mốc để date_bin chia khung: 00:00 giờ VN, nên nến 1d bắt đầu lúc 00:00 +07
// (không phải 00:00 UTC = 07:00 sáng VN). Các khung nhỏ hơn không bị ảnh hưởng vì lệch múi giờ là số giờ chẵn.
var candleOrigin = time.Date(2000, 1, 1, 0, 0, 0, 0, time.FixedZone("ICT", 7*60*60))

type candleRepository struct {
	pool *pgxpool.Pool
}

// NewCandleRepository trả về implementation của domain.CandleRepository dùng Postgres.
func NewCandleRepository(pool *pgxpool.Pool) domain.CandleRepository {
	return &candleRepository{pool: pool}
}

// pgInterval chuyển time.Duration sang chuỗi interval Postgres hiểu được, vd "300 seconds".
func pgInterval(d time.Duration) string {
	return fmt.Sprintf("%d seconds", int64(d/time.Second))
}

const upsertCandleConflict = `
	ON CONFLICT (symbol_id, timeframe, open_time) DO UPDATE SET
		open_price = EXCLUDED.open_price,
		high_price = EXCLUDED.high_price,
		low_price = EXCLUDED.low_price,
		close_price = EXCLUDED.close_price,
		volume = EXCLUDED.volume`

func (r *candleRepository) Save(ctx context.Context, c *domain.Candle) error {
	query := `
		INSERT INTO candles (id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, volume)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)` + upsertCandleConflict

	_, err := r.pool.Exec(ctx, query,
		c.ID, c.SymbolID, c.Timeframe, c.OpenTime, c.OpenPrice, c.HighPrice, c.LowPrice, c.ClosePrice, c.Volume,
	)
	if err != nil {
		return fmt.Errorf("lỗi upsert candle %s %s %s: %w", c.SymbolID, c.Timeframe, c.OpenTime, err)
	}
	return nil
}

func (r *candleRepository) FindRange(ctx context.Context, symbolID, timeframe string, from, to time.Time) ([]domain.Candle, error) {
	query := `
		SELECT id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, COALESCE(volume, 0)
		FROM candles
		WHERE symbol_id = $1 AND timeframe = $2 AND open_time >= $3 AND open_time < $4
		ORDER BY open_time`

	rows, err := r.pool.Query(ctx, query, symbolID, timeframe, from, to)
	if err != nil {
		return nil, fmt.Errorf("lỗi query candles: %w", err)
	}
	return scanCandles(rows)
}

func (r *candleRepository) FindLatest(ctx context.Context, symbolID, timeframe string, limit int) ([]domain.Candle, error) {
	query := `
		SELECT id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, COALESCE(volume, 0)
		FROM candles
		WHERE symbol_id = $1 AND timeframe = $2
		ORDER BY open_time DESC
		LIMIT $3`

	rows, err := r.pool.Query(ctx, query, symbolID, timeframe, limit)
	if err != nil {
		return nil, fmt.Errorf("lỗi query latest candles: %w", err)
	}

	candles, err := scanCandles(rows)
	if err != nil {
		return nil, err
	}
	// Query lấy mới -> cũ để LIMIT đúng N nến cuối, đảo lại thành cũ -> mới cho phía tính indicator/vẽ chart
	for i, j := 0, len(candles)-1; i < j; i, j = i+1, j-1 {
		candles[i], candles[j] = candles[j], candles[i]
	}
	return candles, nil
}

func scanCandles(rows pgx.Rows) ([]domain.Candle, error) {
	defer rows.Close()

	var candles []domain.Candle
	for rows.Next() {
		var c domain.Candle
		if err := rows.Scan(
			&c.ID, &c.SymbolID, &c.Timeframe, &c.OpenTime,
			&c.OpenPrice, &c.HighPrice, &c.LowPrice, &c.ClosePrice, &c.Volume,
		); err != nil {
			return nil, fmt.Errorf("lỗi scan candle: %w", err)
		}
		candles = append(candles, c)
	}
	return candles, rows.Err()
}

// touchedBuckets là CTE chung: các cặp (symbol, khung) có tick được ghi sau since ($3).
// $1 = độ dài khung, $2 = mốc chia khung.
//
// Dữ liệu của từng cặp được đọc bằng LATERAL (vòng lặp từng cặp, dùng index (symbol_id, ..., thời gian)).
// JOIN thường thì Postgres có thể chọn hash join: quét tuần tự CẢ bảng candles / prices rồi sắp xếp tràn ra đĩa.
// Chạy mỗi 30 giây, kế hoạch đó đã đọc ~1,9 TB và ghi ~1,3 TB file tạm trong 12 giờ (14/12/2026).
const touchedBuckets = `
	WITH touched AS (
		SELECT DISTINCT symbol_id, date_bin($1::interval, recorded_at, $2) AS bucket
		FROM prices
		WHERE ingested_at > $3
	)`

func (r *candleRepository) AggregateFromPrices(ctx context.Context, tf domain.Timeframe, since time.Time) (int64, error) {
	// Cổ phiếu: mỗi dòng prices đã là 1 nến SSI tròn phút -> nến 1m giữ nguyên OHLC của SSI.
	// Crypto: nhiều tick/phút -> open = tick đầu, close = tick cuối, volume cộng dồn.
	// Index: SSI chỉ gửi 1 snapshot / phút, không có OHLC, volume là LŨY KẾ trong ngày -> so với snapshot cuối
	// trước khung (cùng ngày VN): open = giá trị snapshot đó (nến có thân thay vì 1 vạch), volume = phần tăng
	// thêm của lũy kế. Snapshot đầu ngày không có mốc -> open = chính nó, volume = lũy kế (tính từ 0).
	// Nhờ vậy volume nến 1m của mọi loại tài sản đều là khối lượng riêng của khung -> khung lớn chỉ cần cộng.
	query := touchedBuckets + `,
	agg AS (
		SELECT t.symbol_id, t.bucket, s.asset_type, b.*
		FROM touched t
		JOIN symbols s ON s.id = t.symbol_id
		CROSS JOIN LATERAL (
			SELECT
				(array_agg(COALESCE(p.open_price, p.price) ORDER BY p.recorded_at))[1] AS open_price,
				MAX(COALESCE(p.high_price, p.price)) AS high_price,
				MIN(COALESCE(p.low_price, p.price)) AS low_price,
				(array_agg(p.price ORDER BY p.recorded_at DESC))[1] AS close_price,
				COALESCE(SUM(p.volume), 0) AS volume_sum,
				COALESCE(MAX(p.volume), 0) AS volume_max,
				count(*) AS ticks
			FROM prices p
			WHERE p.symbol_id = t.symbol_id
				AND p.recorded_at >= t.bucket
				AND p.recorded_at < t.bucket + $1::interval
		) b
		WHERE b.ticks > 0
	)
	INSERT INTO candles (id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, volume)
	SELECT gen_random_uuid()::text, a.symbol_id, $4, a.bucket,
		COALESCE(prev.price, a.open_price),
		GREATEST(a.high_price, COALESCE(prev.price, a.open_price)),
		LEAST(a.low_price, COALESCE(prev.price, a.open_price)),
		a.close_price,
		CASE WHEN a.asset_type = 'index' THEN GREATEST(a.volume_max - COALESCE(prev.volume, 0), 0) ELSE a.volume_sum END
	FROM agg a
	LEFT JOIN LATERAL (
		SELECT p.price, COALESCE(p.volume, 0) AS volume
		FROM prices p
		WHERE a.asset_type = 'index'
			AND p.symbol_id = a.symbol_id
			AND p.recorded_at < a.bucket
			AND p.recorded_at >= date_bin('1 day'::interval, a.bucket, $2)
		ORDER BY p.recorded_at DESC
		LIMIT 1
	) prev ON true` + upsertCandleConflict

	tag, err := r.pool.Exec(ctx, query, pgInterval(tf.Duration), candleOrigin, since, tf.Name)
	if err != nil {
		return 0, fmt.Errorf("lỗi gộp nến %s từ prices: %w", tf.Name, err)
	}
	return tag.RowsAffected(), nil
}

func (r *candleRepository) RollupFromCandles(ctx context.Context, base, tf domain.Timeframe, since time.Time) (int64, error) {
	query := touchedBuckets + `
		INSERT INTO candles (id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, volume)
		SELECT gen_random_uuid()::text, t.symbol_id, $4, t.bucket,
			b.open_price, b.high_price, b.low_price, b.close_price, b.volume
		FROM touched t
		CROSS JOIN LATERAL (
			SELECT
				(array_agg(c.open_price ORDER BY c.open_time))[1] AS open_price,
				MAX(c.high_price) AS high_price,
				MIN(c.low_price) AS low_price,
				(array_agg(c.close_price ORDER BY c.open_time DESC))[1] AS close_price,
				COALESCE(SUM(c.volume), 0) AS volume,
				count(*) AS bars
			FROM candles c
			WHERE c.symbol_id = t.symbol_id
				AND c.timeframe = $5
				AND c.open_time >= t.bucket
				AND c.open_time < t.bucket + $1::interval
		) b
		WHERE b.bars > 0` + upsertCandleConflict

	tag, err := r.pool.Exec(ctx, query, pgInterval(tf.Duration), candleOrigin, since, tf.Name, base.Name)
	if err != nil {
		return 0, fmt.Errorf("lỗi gộp nến %s từ nến %s: %w", tf.Name, base.Name, err)
	}
	return tag.RowsAffected(), nil
}
