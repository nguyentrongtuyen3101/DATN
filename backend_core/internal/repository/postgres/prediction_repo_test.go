package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// Integration test - cách chạy xem candle_repo_test.go. Cần migration 000011 (unique index predictions).
func TestPredictionRepository_FindRecentLatestPerTarget(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	repo := NewPredictionRepository(pool)
	symbolID := uuid.NewString() // không có khoá ngoại -> không cần tạo symbol
	t.Cleanup(func() {
		pool.Exec(ctx, "DELETE FROM predictions WHERE symbol_id = $1", symbolID)
		pool.Close()
	})

	now := time.Now().UTC().Truncate(time.Minute)
	insert := func(model string, target time.Time, price float64, createdAgo time.Duration, confidence any) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO predictions (id, symbol_id, model_name, target_time, predicted_price, confidence, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, uuid.NewString(), symbolID, model, target, price, confidence, now.Add(-createdAgo)); err != nil {
			t.Fatal(err)
		}
	}
	insert("xgb-crypto-old", now.Add(-48*time.Hour), 90, 49*time.Hour, 0.51) // ngoài khoảng
	insert("xgb-crypto-old", now.Add(time.Hour), 100, 10*time.Minute, 0.51)
	insert("xgb-crypto-new", now.Add(time.Hour), 101, time.Minute, nil) // cùng thời điểm, ghi sau -> được chọn
	insert("xgb-crypto-new", now.Add(2*time.Hour), 102, time.Minute, 0.53)

	got, err := repo.FindRecent(ctx, symbolID, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("muốn 2 dự đoán (mỗi thời điểm 1), nhận %d: %+v", len(got), got)
	}
	if got[0].ModelName != "xgb-crypto-new" || got[0].PredictedPrice != 101 || got[0].Confidence != nil {
		t.Errorf("thời điểm +1h phải lấy bản ghi mới nhất (101, confidence null), nhận %+v", got[0])
	}
	if !got[0].TargetTime.Before(got[1].TargetTime) || got[1].Confidence == nil || *got[1].Confidence != 0.53 {
		t.Errorf("sai thứ tự / confidence: %+v", got)
	}
}

// TopSignals đọc mọi mã -> DB test phải không có dự đoán còn hiệu lực của mã khác (DB test riêng, trống)
func TestPredictionRepository_TopSignals(t *testing.T) {
	fx := newCandleFixture(t)
	repo := NewPredictionRepository(fx.pool)
	t.Cleanup(func() { fx.pool.Exec(fx.ctx, "DELETE FROM predictions WHERE symbol_id = ANY($1)", fx.symbolIDs) })

	now := time.Now().UTC().Truncate(time.Minute)
	price := func(s *domain.Symbol, v float64) {
		t.Helper()
		p := &domain.Price{ID: uuid.NewString(), SymbolID: s.ID, Price: v, Source: "test", RecordedAt: now.Add(-time.Minute)}
		if err := fx.prices.Save(fx.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	predict := func(s *domain.Symbol, target time.Duration, v float64, createdAgo time.Duration) {
		t.Helper()
		if _, err := fx.pool.Exec(fx.ctx, `INSERT INTO predictions (id, symbol_id, model_name, target_time, predicted_price, confidence, created_at)
			VALUES ($1, $2, 'xgb-test', $3, $4, 0.55, $5)`, uuid.NewString(), s.ID, now.Add(target), v, now.Add(-createdAgo)); err != nil {
			t.Fatal(err)
		}
	}
	price(fx.crypto, 100)
	price(fx.stock, 50)
	price(fx.index, 10)

	predict(fx.crypto, 2*time.Hour, 130, 30*time.Hour)     // quá cũ -> bỏ
	predict(fx.crypto, time.Hour, 103, 5*time.Minute)      // +3%: bản mới nhất của crypto
	predict(fx.stock, -time.Hour, 10, 2*time.Hour)         // đã tới hạn -> bỏ dù chênh lệch lớn
	predict(fx.stock, 30*time.Minute, 49, 3*time.Minute)   // -2%
	predict(fx.index, 30*time.Minute, 10.1, 3*time.Minute) // +1%

	got, err := repo.TopSignals(fx.ctx, now, now.Add(-24*time.Hour), 10)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, s := range got {
		order = append(order, s.Symbol.Ticker)
	}
	want := []string{fx.crypto.Ticker, fx.stock.Ticker, fx.index.Ticker}
	if len(got) != 3 || order[0] != want[0] || order[1] != want[1] || order[2] != want[2] {
		t.Fatalf("thứ tự %v, muốn %v (theo |mức thay đổi| giảm dần)", order, want)
	}
	if c := got[0].ExpectedChangePercent(); c < 2.99 || c > 3.01 || got[0].CurrentPrice != 100 {
		t.Errorf("crypto: kỳ vọng +3%% so với giá 100, nhận %.4f%% / %v", c, got[0].CurrentPrice)
	}
	if c := got[1].ExpectedChangePercent(); c > -1.99 || c < -2.01 {
		t.Errorf("stock: kỳ vọng -2%%, nhận %.4f%%", c)
	}

	if two, _ := repo.TopSignals(fx.ctx, now, now.Add(-24*time.Hour), 2); len(two) != 2 {
		t.Errorf("limit 2 -> %d tín hiệu", len(two))
	}
}
