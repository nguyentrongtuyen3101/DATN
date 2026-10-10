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
const touchedBuckets = `
	WITH touched AS (
		SELECT DISTINCT symbol_id, date_bin($1::interval, recorded_at, $2) AS bucket
		FROM prices
		WHERE ingested_at > $3
	)`

// volumeAgg: index gửi TotalMatchVol là khối lượng LŨY KẾ trong ngày -> lấy giá trị lớn nhất
// (= lũy kế tại cuối khung). Cổ phiếu/crypto là khối lượng của từng nến/tick -> cộng dồn.
const volumeAgg = `CASE WHEN s.asset_type = 'index' THEN MAX(%[1]s.volume) ELSE COALESCE(SUM(%[1]s.volume), 0) END`

func (r *candleRepository) AggregateFromPrices(ctx context.Context, tf domain.Timeframe, since time.Time) (int64, error) {
	// Cổ phiếu: mỗi dòng prices đã là 1 nến SSI tròn phút -> nến 1m giữ nguyên OHLC của SSI.
	// Crypto: nhiều tick/phút -> open = tick đầu, close = tick cuối.
	// Index: không có OHLC (NULL) -> dùng giá trị điểm của từng snapshot.
	query := touchedBuckets + `
		INSERT INTO candles (id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, volume)
		SELECT gen_random_uuid()::text, t.symbol_id, $4, t.bucket,
			(array_agg(COALESCE(p.open_price, p.price) ORDER BY p.recorded_at))[1],
			MAX(COALESCE(p.high_price, p.price)),
			MIN(COALESCE(p.low_price, p.price)),
			(array_agg(p.price ORDER BY p.recorded_at DESC))[1],
			` + fmt.Sprintf(volumeAgg, "p") + `
		FROM touched t
		JOIN symbols s ON s.id = t.symbol_id
		JOIN prices p ON p.symbol_id = t.symbol_id
			AND p.recorded_at >= t.bucket
			AND p.recorded_at < t.bucket + $1::interval
		GROUP BY t.symbol_id, t.bucket, s.asset_type` + upsertCandleConflict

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
			(array_agg(c.open_price ORDER BY c.open_time))[1],
			MAX(c.high_price),
			MIN(c.low_price),
			(array_agg(c.close_price ORDER BY c.open_time DESC))[1],
			` + fmt.Sprintf(volumeAgg, "c") + `
		FROM touched t
		JOIN symbols s ON s.id = t.symbol_id
		JOIN candles c ON c.symbol_id = t.symbol_id
			AND c.timeframe = $5
			AND c.open_time >= t.bucket
			AND c.open_time < t.bucket + $1::interval
		GROUP BY t.symbol_id, t.bucket, s.asset_type` + upsertCandleConflict

	tag, err := r.pool.Exec(ctx, query, pgInterval(tf.Duration), candleOrigin, since, tf.Name, base.Name)
	if err != nil {
		return 0, fmt.Errorf("lỗi gộp nến %s từ nến %s: %w", tf.Name, base.Name, err)
	}
	return tag.RowsAffected(), nil
}
