package postgres

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// Integration test - cách chạy xem candle_repo_test.go.
func TestWatchlistRepository(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	repo := NewWatchlistRepository(pool)

	principal, a, b := uuid.NewString(), uuid.NewString(), uuid.NewString()
	p := "W" + uuid.NewString()[:5]
	t.Cleanup(func() {
		pool.Exec(ctx, "DELETE FROM principals WHERE id = $1", principal) // xoá kèm watchlist (cascade)
		pool.Exec(ctx, "DELETE FROM symbols WHERE id = ANY($1)", []string{a, b})
		pool.Close()
	})
	if _, err := pool.Exec(ctx, "INSERT INTO principals (id, entra_oid) VALUES ($1, $2)", principal, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO symbols (id, ticker, name, asset_type, exchange, is_active, is_tracked)
		VALUES ($1, $2, 'A', 'stock', 'HOSE', true, true), ($3, $4, 'B', 'crypto', NULL, true, true)`, a, p+"A", b, p+"B"); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{b, a, b} { // thêm trùng b không lỗi
		if err := repo.Add(ctx, principal, id); err != nil {
			t.Fatal(err)
		}
	}
	list, err := repo.List(ctx, principal)
	if err != nil || len(list) != 2 || list[0].ID != b || list[1].Exchange != "HOSE" {
		t.Fatalf("List = %+v, %v; muốn [B, A] theo thứ tự thêm", list, err)
	}

	if err := repo.Remove(ctx, principal, b); err != nil {
		t.Fatal(err)
	}
	if err := repo.Remove(ctx, principal, b); err != nil { // bỏ lần 2 không lỗi
		t.Fatal(err)
	}
	if list, _ := repo.List(ctx, principal); len(list) != 1 || list[0].ID != a {
		t.Errorf("sau khi bỏ B còn %+v, muốn [A]", list)
	}
}

func TestPrincipalAdminAndSystemStats(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	principals := NewPrincipalRepository(pool)
	repo := NewPrincipalAdminRepository(pool)

	created, err := principals.CreateWithRoles(ctx, &domain.Principal{ID: uuid.NewString(), EntraOID: uuid.NewString(), Roles: []string{"user"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, "DELETE FROM principals WHERE id = $1", created.ID)
		pool.Close()
	})

	if err := repo.AddRole(ctx, created.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	u, err := repo.FindUser(ctx, created.ID)
	if err != nil || len(u.Roles) != 2 || u.Roles[0] != "admin" {
		t.Fatalf("sau khi cấp admin: %+v, %v", u, err)
	}
	if err := repo.RemoveRole(ctx, created.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if u, _ := repo.FindUser(ctx, created.ID); len(u.Roles) != 1 || u.Roles[0] != "user" {
		t.Errorf("sau khi thu admin còn %v", u.Roles)
	}
	if _, err := repo.FindUser(ctx, "khong-co"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("người dùng không tồn tại phải ErrNotFound, nhận %v", err)
	}
	users, err := repo.ListUsers(ctx)
	if err != nil || len(users) == 0 {
		t.Errorf("ListUsers = %d, %v", len(users), err)
	}

	stats, err := NewSystemStatsRepository(pool).DataStats(ctx)
	if err != nil || stats.DatabaseBytes <= 0 {
		t.Errorf("DataStats = %+v, %v", stats, err)
	}
}

func TestSymbolRepository_TopByTradingValue(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	p := "T" + uuid.NewString()[:4]
	ids := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	t.Cleanup(func() {
		pool.Exec(ctx, "DELETE FROM candles WHERE symbol_id = ANY($1)", ids)
		pool.Exec(ctx, "DELETE FROM symbols WHERE id = ANY($1)", ids)
		pool.Close()
	})
	// A: giá trị 100 x 1000 = 100k; B: 50 x 5000 = 250k (lớn nhất); C: nến của phiên trước -> không tính
	for i, row := range []struct {
		ticker        string
		close, volume float64
		daysAgo       int
	}{{p + "A", 100, 1000, 0}, {p + "B", 50, 5000, 0}, {p + "C", 1000, 1e6, 1}} {
		if _, err := pool.Exec(ctx, `INSERT INTO symbols (id, ticker, name, asset_type, exchange, is_active, is_tracked)
			VALUES ($1, $2, $2, 'stock', 'HOSE', true, true)`, ids[i], row.ticker); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO candles (id, symbol_id, timeframe, open_time, open_price, high_price, low_price, close_price, volume)
			VALUES ($1, $2, '1d', date_trunc('day', now() + interval '1 day') - make_interval(days => $3), $4, $4, $4, $4, $5)`,
			uuid.NewString(), ids[i], row.daysAgo, row.close, row.volume); err != nil {
			t.Fatal(err)
		}
	}

	top, err := NewSymbolRepository(pool).TopByTradingValue(ctx, "stock", 10)
	if err != nil {
		t.Fatal(err)
	}
	var mine []string
	for _, s := range top {
		if len(s.Ticker) > len(p) && s.Ticker[:len(p)] == p {
			mine = append(mine, s.Ticker)
		}
	}
	if len(mine) != 2 || mine[0] != p+"B" || mine[1] != p+"A" {
		t.Errorf("top = %v, muốn [B A] (C thuộc phiên trước)", mine)
	}
}
