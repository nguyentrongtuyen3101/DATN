package postgres

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// Integration test - cách chạy xem candle_repo_test.go.

// track: phân tích chỉ xét mã đang được lấy giá (is_tracked), fixture tạo mã chưa bật cờ này
func (fx *candleFixture) track(t *testing.T) {
	t.Helper()
	if _, err := fx.pool.Exec(fx.ctx, "UPDATE symbols SET is_tracked = true WHERE id = ANY($1)", fx.symbolIDs); err != nil {
		t.Fatal(err)
	}
}

func (fx *candleFixture) candle(t *testing.T, s *domain.Symbol, tf string, at time.Time, close, volume float64) {
	t.Helper()
	c := &domain.Candle{ID: uuid.NewString(), SymbolID: s.ID, Timeframe: tf, OpenTime: at,
		OpenPrice: close, HighPrice: close, LowPrice: close, ClosePrice: close, Volume: volume}
	if err := fx.candles.Save(fx.ctx, c); err != nil {
		t.Fatal(err)
	}
}

func TestAnalysisRepository_RecentAnomalyStats(t *testing.T) {
	fx := newCandleFixture(t)
	repo := NewAnalysisRepository(fx.pool)
	now := time.Now().UTC().Truncate(5 * time.Minute)

	// 49 nến 5 phút của crypto, nến mới nhất khối lượng gấp 10 lần; nến của stock đã cũ -> không lấy
	last := now.Add(-10 * time.Minute)
	for i := 48; i >= 0; i-- {
		vol := 100.0
		if i == 0 {
			vol = 1000
		}
		fx.candle(t, fx.crypto, "5m", last.Add(-time.Duration(i)*5*time.Minute), 100+float64(i%2), vol)
	}
	fx.candle(t, fx.stock, "5m", now.Add(-3*time.Hour), 50, 10)
	fx.track(t)

	stats, err := repo.RecentAnomalyStats(fx.ctx, now.Add(-6*time.Minute), now.Add(-20*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var mine []domain.AnomalyStat
	for _, s := range stats {
		if s.Symbol.ID == fx.crypto.ID || s.Symbol.ID == fx.stock.ID {
			mine = append(mine, s)
		}
	}
	if len(mine) != 1 || mine[0].Symbol.ID != fx.crypto.ID {
		t.Fatalf("muốn đúng 1 mã (crypto) có nến mới, nhận %+v", mine)
	}
	st := mine[0]
	if !st.OpenTime.Equal(last) || st.Volume != 1000 || st.AvgPrevVol == nil || *st.AvgPrevVol != 100 {
		t.Errorf("nến mới nhất / KL trung bình sai: %+v", st)
	}
	if st.PrevBarCount != 47 || st.Return == nil || st.StdPrevRet == nil {
		t.Errorf("48 nến trước -> 47 return để so, nhận %d (return %v, std %v)", st.PrevBarCount, st.Return, st.StdPrevRet)
	}
}

func TestAnalysisRepository_RiskProfiles(t *testing.T) {
	fx := newCandleFixture(t)
	repo := NewAnalysisRepository(fx.pool)
	btc := fx.addSymbol(t, "BTCUSDT", "crypto") // DB test riêng: chưa có BTCUSDT thật
	fx.track(t)
	start := time.Now().UTC().Truncate(time.Hour).Add(-80 * time.Hour)

	// BTC dao động ±1% mỗi giờ; coin dao động gấp đôi cùng chiều -> beta 2, tương quan 1
	pb, pc := 100.0, 100.0
	for i := 0; i < 70; i++ {
		at := start.Add(time.Duration(i) * time.Hour)
		fx.candle(t, btc, "1h", at, pb, 1)
		fx.candle(t, fx.crypto, "1h", at, pc, 1)
		step := 0.01
		if i%2 == 1 {
			step = -0.01
		}
		pb *= math.Exp(step)
		pc *= math.Exp(2 * step)
	}
	if _, err := repo.RefreshRiskProfiles(fx.ctx, start); err != nil {
		t.Fatal(err)
	}
	p, err := repo.FindRiskProfile(fx.ctx, fx.crypto.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Benchmark != "BTCUSDT" || p.Samples != 69 {
		t.Errorf("benchmark %s, samples %d", p.Benchmark, p.Samples)
	}
	if p.Beta == nil || math.Abs(*p.Beta-2) > 1e-6 || p.Correlation == nil || math.Abs(*p.Correlation-1) > 1e-6 {
		t.Errorf("beta %v, corr %v - muốn 2 và 1", p.Beta, p.Correlation)
	}
	// σ 1 giờ ≈ 2% -> năm hoá ≈ 0.02 x sqrt(8760) ≈ 1.87 -> rủi ro cao; sụt giảm từ đỉnh ≈ -2%
	if p.Level == nil || *p.Level != domain.RiskLevelHigh || p.Volatility == nil || *p.Volatility < 1.5 {
		t.Errorf("level %v, volatility %v", p.Level, p.Volatility)
	}
	if p.MaxDrawdown == nil || math.Abs(*p.MaxDrawdown-(math.Exp(-0.02)-1)) > 1e-6 {
		t.Errorf("max drawdown %v", p.MaxDrawdown)
	}
	if _, err := repo.FindRiskProfile(fx.ctx, fx.stock.ID); err == nil {
		t.Error("mã không có nến 1 giờ phải ErrNotFound")
	}
	t.Cleanup(func() { fx.pool.Exec(fx.ctx, "DELETE FROM symbol_risk WHERE symbol_id = ANY($1)", fx.symbolIDs) })
}

func TestPredictionRepository_Accuracy(t *testing.T) {
	fx := newCandleFixture(t)
	repo := NewPredictionRepository(fx.pool)
	t.Cleanup(func() { fx.pool.Exec(fx.ctx, "DELETE FROM predictions WHERE symbol_id = ANY($1)", fx.symbolIDs) })
	now := time.Now().UTC().Truncate(time.Minute)

	price := func(at time.Time, v float64) {
		t.Helper()
		p := &domain.Price{ID: uuid.NewString(), SymbolID: fx.crypto.ID, Price: v, Source: "test", RecordedAt: at}
		if err := fx.prices.Save(fx.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	predict := func(target time.Time, base, pred, lo, hi any) {
		t.Helper()
		if _, err := fx.pool.Exec(fx.ctx, `INSERT INTO predictions
			(id, symbol_id, model_name, target_time, predicted_price, confidence, base_price, lower_price, upper_price)
			VALUES ($1, $2, 'xgb-test', $3, $4, 0.55, $5, $6, $7)`,
			uuid.NewString(), fx.crypto.ID, target, pred, base, lo, hi); err != nil {
			t.Fatal(err)
		}
	}
	t1, t2, t3, t4 := now.Add(-4*time.Hour), now.Add(-3*time.Hour), now.Add(-2*time.Hour), now.Add(-time.Hour)
	price(t1.Add(-time.Minute), 101) // giá thật lúc t1 = 101
	price(t2.Add(-time.Minute), 101)
	price(t3.Add(-time.Minute), 100)
	price(t4.Add(-time.Minute), 120)
	predict(t1, 100, 102.0, 99.0, 103.0) // đoán tăng, thật tăng, trong khoảng
	predict(t2, 100, 98.0, 97.0, 99.5)   // đoán giảm, thật tăng, ngoài khoảng
	predict(t3, 100, 101.0, nil, nil)    // giá thật đứng yên -> không tính đúng / sai chiều; không có khoảng
	predict(t4, nil, 110.0, nil, nil)    // dự đoán bản cũ (không có giá gốc) -> bỏ

	a, err := repo.Accuracy(fx.ctx, fx.crypto.ID, now.Add(-24*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Evaluated != 3 || a.Moved != 2 || a.DirectionHits != 1 || a.WithInterval != 2 || a.InInterval != 1 {
		t.Errorf("kiểm chứng sai: %+v", a)
	}
	wantErr := (math.Abs(102.0/101-1) + math.Abs(98.0/101-1) + math.Abs(101.0/100-1)) / 3 * 100
	if a.MeanAbsErrPct == nil || math.Abs(*a.MeanAbsErrPct-wantErr) > 1e-6 {
		t.Errorf("sai số TB %v, muốn %v", a.MeanAbsErrPct, wantErr)
	}
}
