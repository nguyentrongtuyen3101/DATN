package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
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
