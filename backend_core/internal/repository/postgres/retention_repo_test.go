package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Integration test - cách chạy xem candle_repo_test.go.
func TestRetentionRepository_DeletesOnlyOldRowsOfThatSymbol(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	repo := NewRetentionRepository(pool)

	target, other := uuid.NewString(), uuid.NewString() // symbol_id không có khoá ngoại -> không cần tạo symbol
	t.Cleanup(func() {
		ids := []string{target, other}
		pool.Exec(ctx, "DELETE FROM prices WHERE symbol_id = ANY($1)", ids)
		pool.Exec(ctx, "DELETE FROM candles WHERE symbol_id = ANY($1)", ids)
		pool.Close()
	})

	now := time.Now().UTC().Truncate(time.Minute)
	old, recent := now.Add(-40*24*time.Hour), now.Add(-time.Hour)
	for _, sid := range []string{target, other} {
		for _, at := range []time.Time{old, recent} {
			if _, err := pool.Exec(ctx, `INSERT INTO prices (id, symbol_id, price, volume, source, recorded_at)
				VALUES ($1, $2, 1, 1, 'test', $3)`, uuid.NewString(), sid, at); err != nil {
				t.Fatal(err)
			}
			for _, tf := range []string{"1m", "1h"} {
				if _, err := pool.Exec(ctx, `INSERT INTO candles (id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, volume)
					VALUES ($1, $2, $3, $4, 1, 1, 1, 1, 1)`, uuid.NewString(), sid, tf, at); err != nil {
					t.Fatal(err)
				}
			}
		}
	}

	cutoff := now.Add(-30 * 24 * time.Hour)
	if n, err := repo.DeletePricesBefore(ctx, target, cutoff); err != nil || n != 1 {
		t.Errorf("DeletePricesBefore = %d, %v; muốn 1", n, err)
	}
	if n, err := repo.DeleteCandlesBefore(ctx, target, "1m", cutoff); err != nil || n != 1 {
		t.Errorf("DeleteCandlesBefore(1m) = %d, %v; muốn 1", n, err)
	}

	count := func(query, sid string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, query, sid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("SELECT count(*) FROM prices WHERE symbol_id = $1", target); n != 1 {
		t.Errorf("mã bị dọn còn %d tick, muốn 1 (tick gần đây)", n)
	}
	if n := count("SELECT count(*) FROM candles WHERE symbol_id = $1", target); n != 3 {
		t.Errorf("mã bị dọn còn %d nến, muốn 3 (1m gần đây + 2 nến 1h)", n)
	}
	if n := count("SELECT count(*) FROM prices WHERE symbol_id = $1", other); n != 2 {
		t.Errorf("mã khác bị xoá nhầm: còn %d tick, muốn 2", n)
	}

	if _, err := repo.ListSymbolIDs(ctx); err != nil {
		t.Errorf("ListSymbolIDs lỗi: %v", err)
	}
}
