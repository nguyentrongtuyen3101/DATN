package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// Integration test - cách chạy xem candle_repo_test.go. Đánh dấu ngừng tác động tới MỌI mã cùng loại
// trong DB nên chỉ chạy trên DB riêng cho test; test dùng loại "index" và chỉ kiểm tra mã của chính nó.
func TestSymbolRepository_SyncBatch(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	repo := NewSymbolRepository(pool)

	p := "T" + uuid.NewString()[:5] // tiền tố riêng cho lần chạy này
	a, b, c := p+"A", p+"B", p+"C"
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "DELETE FROM symbols WHERE ticker = ANY($1)", []string{a, b, c}); err != nil {
			t.Errorf("dọn symbol lỗi: %v", err)
		}
		pool.Close()
	})

	sym := func(ticker, name string) domain.Symbol {
		return domain.Symbol{Ticker: ticker, Name: name, AssetType: "index", Exchange: "HOSE", IsActive: true}
	}
	tracked := func(s domain.Symbol) domain.Symbol { s.IsTracked = true; return s }
	ranked := func(s domain.Symbol, rank int32) domain.Symbol { s.VolumeRank = &rank; return s }
	rankOf := func(ticker string) *int32 {
		t.Helper()
		found, err := repo.FindByTicker(ctx, ticker)
		if err != nil {
			t.Fatalf("đọc %s lỗi: %v", ticker, err)
		}
		return found.VolumeRank
	}
	state := func(ticker string) (id, name string, active bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, "SELECT id, name, is_active FROM symbols WHERE ticker = $1", ticker).
			Scan(&id, &name, &active); err != nil {
			t.Fatalf("đọc %s lỗi: %v", ticker, err)
		}
		return
	}

	// Lần 1: thêm mới A (đang theo dõi giá), B, C (không có sàn - như mã watchlist SSI chưa liệt kê)
	noExchange := sym(c, "C")
	noExchange.Exchange = ""
	res, err := repo.SyncBatch(ctx, []domain.Symbol{ranked(tracked(sym(a, "A")), 5), sym(b, "B"), noExchange}, "")
	if err != nil || res.Upserted != 3 {
		t.Fatalf("lần 1: %+v, %v", res, err)
	}
	idA, _, _ := state(a)

	// Đọc lại được mã không có sàn (exchange NULL) - trước đây làm FindByTicker lỗi -> tick vào DLQ
	if found, err := repo.FindByTicker(ctx, c); err != nil || found.Exchange != "" {
		t.Fatalf("FindByTicker mã không có sàn: %+v, %v", found, err)
	}
	if found, _ := repo.FindByTicker(ctx, a); !found.IsTracked {
		t.Error("A gửi lên với tracked = true nhưng đọc lại không tracked")
	}

	if r := rankOf(a); r == nil || *r != 5 {
		t.Errorf("hạng A = %v, muốn 5", r)
	}
	if r := rankOf(b); r != nil {
		t.Errorf("B không gửi hạng nhưng có hạng %d", *r)
	}

	// Lần 2: danh sách đầy đủ chỉ còn A (đổi tên) và B -> C bị ngừng, A giữ nguyên id
	res, err = repo.SyncBatch(ctx, []domain.Symbol{sym(a, "A mới"), ranked(sym(b, "B"), 2)}, "index")
	if err != nil {
		t.Fatalf("lần 2 lỗi: %v", err)
	}
	if id, name, active := state(a); id != idA || name != "A mới" || !active {
		t.Errorf("A sau lần 2: id đổi=%t name=%q active=%t", id != idA, name, active)
	}
	if found, _ := repo.FindByTicker(ctx, a); found.IsTracked {
		t.Error("A gửi lại với tracked = false (rời watchlist) nhưng vẫn tracked")
	}
	if r := rankOf(a); r == nil || *r != 5 {
		t.Errorf("A gửi lại không kèm hạng phải giữ hạng cũ 5, nhận %v", r)
	}
	if r := rankOf(b); r == nil || *r != 2 {
		t.Errorf("hạng B = %v, muốn 2", r)
	}
	if _, _, active := state(c); active {
		t.Error("C không còn trong danh sách đầy đủ nhưng vẫn active")
	}
	if res.Deactivated < 1 {
		t.Errorf("Deactivated = %d, muốn >= 1", res.Deactivated)
	}

	// Lần 3: C niêm yết lại -> bật lại; lô không đầy đủ thì không ngừng ai.
	// A gửi kèm dạng đăng ký bù (tên = mã, không có sàn) -> giữ tên + sàn cũ
	placeholder := sym(a, a)
	placeholder.Exchange = ""
	if _, err = repo.SyncBatch(ctx, []domain.Symbol{sym(c, "C"), placeholder}, ""); err != nil {
		t.Fatalf("lần 3 lỗi: %v", err)
	}
	if found, _ := repo.FindByTicker(ctx, a); found.Name != "A mới" || found.Exchange != "HOSE" {
		t.Errorf("đăng ký bù không được ghi đè thông tin cũ: name=%q exchange=%q", found.Name, found.Exchange)
	}
	for _, ticker := range []string{a, b, c} {
		if _, _, active := state(ticker); !active {
			t.Errorf("%s phải active sau lần 3", ticker)
		}
	}

	n, err := repo.CountActive(ctx, "index")
	if err != nil || n < 3 {
		t.Errorf("CountActive(index) = %d, %v; muốn >= 3", n, err)
	}
}
