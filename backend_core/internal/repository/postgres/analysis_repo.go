package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type analysisRepository struct{ pool *pgxpool.Pool }

// NewAnalysisRepository trả về implementation của domain.AnalysisRepository dùng Postgres.
func NewAnalysisRepository(pool *pgxpool.Pool) domain.AnalysisRepository {
	return &analysisRepository{pool: pool}
}

// anomalyWindow: nến mới nhất + 48 nến trước nó (~4 giờ crypto / gần 1 phiên cổ phiếu) làm mốc "bình thường".
// Chỉ lấy nến trong 4 ngày gần nhất (đủ qua cuối tuần): không so với dữ liệu trước 1 khoảng mất dữ liệu dài.
const anomalyWindow = 49

func (r *analysisRepository) RecentAnomalyStats(ctx context.Context, closedBefore, freshAfter time.Time) ([]domain.AnomalyStat, error) {
	// LATERAL theo từng mã: đọc đúng anomalyWindow nến cuối qua unique index (symbol_id, timeframe, open_time)
	// thay vì quét cả bảng nến
	rows, err := r.pool.Query(ctx, `
		SELECT s.id, s.ticker, s.name, s.asset_type, COALESCE(s.exchange, ''), s.is_active, s.is_tracked, s.volume_rank,
			x.open_time, x.close, x.vol, x.ret, x.avg_prev_vol, x.std_prev_ret, x.prev_count
		FROM symbols s
		CROSS JOIN LATERAL (
			SELECT
				max(open_time) FILTER (WHERE rn = 1) AS open_time,
				max(close) FILTER (WHERE rn = 1) AS close,
				max(vol) FILTER (WHERE rn = 1) AS vol,
				max(ret) FILTER (WHERE rn = 1) AS ret,
				avg(vol) FILTER (WHERE rn > 1) AS avg_prev_vol,
				stddev_samp(ret) FILTER (WHERE rn > 1) AS std_prev_ret,
				count(ret) FILTER (WHERE rn > 1) AS prev_count
			FROM (
				SELECT open_time, close, vol,
					ln(close / NULLIF(lead(close) OVER (ORDER BY open_time DESC), 0)) AS ret,
					row_number() OVER (ORDER BY open_time DESC) AS rn
				FROM (
					SELECT open_time, close_price::float8 AS close, COALESCE(volume, 0)::float8 AS vol
					FROM candles
					WHERE symbol_id = s.id AND timeframe = '5m' AND open_time <= $1 AND close_price > 0
						AND open_time > $1 - interval '4 days'
					ORDER BY open_time DESC
					LIMIT $3
				) b
			) w
		) x
		WHERE s.is_active AND s.is_tracked AND x.open_time > $2`,
		closedBefore, freshAfter, anomalyWindow)
	if err != nil {
		return nil, fmt.Errorf("lỗi query số liệu bất thường: %w", err)
	}
	defer rows.Close()

	var out []domain.AnomalyStat
	for rows.Next() {
		var a domain.AnomalyStat
		s := &a.Symbol
		if err := rows.Scan(&s.ID, &s.Ticker, &s.Name, &s.AssetType, &s.Exchange, &s.IsActive, &s.IsTracked, &s.VolumeRank,
			&a.OpenTime, &a.Close, &a.Volume, &a.Return, &a.AvgPrevVol, &a.StdPrevRet, &a.PrevBarCount); err != nil {
			return nil, fmt.Errorf("lỗi scan số liệu bất thường: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// RiskThresholds: ngưỡng độ biến động năm hoá chia mức rủi ro + số return tối thiểu để đánh giá.
var RiskThresholds = struct {
	LowMax, HighMin float64
	MinSamples      int
}{LowMax: 0.25, HighMin: 0.60, MinSamples: 50}

func (r *analysisRepository) RefreshRiskProfiles(ctx context.Context, since time.Time) (int64, error) {
	// Return 1 giờ của mọi mã (bỏ return bắc qua khoảng mất dữ liệu > 4 ngày - cuối tuần / nghỉ lễ vẫn tính),
	// so với mã tham chiếu cùng thị trường tại cùng giờ.
	// Năm hoá: crypto 24 x 365 nến 1 giờ / năm; chứng khoán ~5 nến / ngày x 250 ngày giao dịch.
	tag, err := r.pool.Exec(ctx, `
		WITH bars AS (
			SELECT c.symbol_id, s.asset_type, c.open_time, c.close_price::float8 AS close,
				ln(c.close_price / NULLIF(lag(c.close_price) OVER w, 0))::float8 AS ret,
				c.open_time - lag(c.open_time) OVER w AS gap
			FROM candles c
			JOIN symbols s ON s.id = c.symbol_id AND s.is_active AND s.is_tracked
			WHERE c.timeframe = '1h' AND c.open_time >= $1 AND c.close_price > 0
			WINDOW w AS (PARTITION BY c.symbol_id ORDER BY c.open_time)
		), rets AS (
			SELECT * FROM bars WHERE ret IS NOT NULL AND gap <= interval '4 days'
		), bench AS (
			SELECT r.open_time, r.ret, CASE WHEN s.ticker = 'BTCUSDT' THEN 'crypto' ELSE 'vn' END AS market
			FROM rets r JOIN symbols s ON s.id = r.symbol_id
			WHERE s.ticker IN ('BTCUSDT', 'VNINDEX')
		), stats AS (
			SELECT r.symbol_id,
				CASE WHEN r.asset_type = 'crypto' THEN 'BTCUSDT' ELSE 'VNINDEX' END AS benchmark,
				stddev_samp(r.ret) * sqrt(CASE WHEN r.asset_type = 'crypto' THEN 24 * 365 ELSE 5 * 250 END) AS volatility,
				regr_slope(r.ret, b.ret) AS beta,
				corr(r.ret, b.ret) AS correlation,
				count(*) AS samples
			FROM rets r
			LEFT JOIN bench b ON b.open_time = r.open_time
				AND b.market = CASE WHEN r.asset_type = 'crypto' THEN 'crypto' ELSE 'vn' END
			GROUP BY r.symbol_id, r.asset_type
		), drawdown AS (
			SELECT symbol_id, min(close / peak - 1) AS max_drawdown
			FROM (SELECT symbol_id, close, max(close) OVER (PARTITION BY symbol_id ORDER BY open_time) AS peak FROM bars) d
			GROUP BY symbol_id
		)
		INSERT INTO symbol_risk (symbol_id, benchmark, volatility, max_drawdown, beta, correlation, level, samples, computed_at)
		SELECT st.symbol_id, st.benchmark, st.volatility, dd.max_drawdown, st.beta, st.correlation,
			CASE
				WHEN st.samples < $4 OR st.volatility IS NULL THEN NULL
				WHEN st.volatility < $2 THEN 'low'
				WHEN st.volatility < $3 THEN 'medium'
				ELSE 'high'
			END,
			st.samples, now()
		FROM stats st JOIN drawdown dd ON dd.symbol_id = st.symbol_id
		ON CONFLICT (symbol_id) DO UPDATE SET
			benchmark = EXCLUDED.benchmark, volatility = EXCLUDED.volatility, max_drawdown = EXCLUDED.max_drawdown,
			beta = EXCLUDED.beta, correlation = EXCLUDED.correlation, level = EXCLUDED.level,
			samples = EXCLUDED.samples, computed_at = EXCLUDED.computed_at`,
		since, RiskThresholds.LowMax, RiskThresholds.HighMin, RiskThresholds.MinSamples)
	if err != nil {
		return 0, fmt.Errorf("lỗi tính hồ sơ rủi ro: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *analysisRepository) FindRiskProfile(ctx context.Context, symbolID string) (*domain.RiskProfile, error) {
	var p domain.RiskProfile
	err := r.pool.QueryRow(ctx, `
		SELECT benchmark, volatility, max_drawdown, beta, correlation, level, samples, computed_at
		FROM symbol_risk WHERE symbol_id = $1`, symbolID).Scan(
		&p.Benchmark, &p.Volatility, &p.MaxDrawdown, &p.Beta, &p.Correlation, &p.Level, &p.Samples, &p.ComputedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("chưa có hồ sơ rủi ro cho symbol_id %s: %w", symbolID, domain.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi query hồ sơ rủi ro: %w", err)
	}
	return &p, nil
}
