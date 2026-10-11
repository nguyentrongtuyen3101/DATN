package cached

import (
	"context"
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type countingRepo struct {
	domain.SymbolRepository
	finds int
}

func (c *countingRepo) FindByTicker(_ context.Context, ticker string) (*domain.Symbol, error) {
	c.finds++
	if ticker == "NOPE" {
		return nil, domain.ErrNotFound
	}
	return &domain.Symbol{ID: "id-" + ticker, Ticker: ticker, IsActive: true}, nil
}

func (c *countingRepo) SyncBatch(context.Context, []domain.Symbol, string) (domain.SymbolSyncResult, error) {
	return domain.SymbolSyncResult{}, nil
}

func TestSymbolCache(t *testing.T) {
	inner := &countingRepo{}
	repo := NewSymbolRepository(inner, time.Minute)
	now := time.Now()
	repo.now = func() time.Time { return now }
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		s, err := repo.FindByTicker(ctx, "HPG")
		if err != nil || s.ID != "id-HPG" {
			t.Fatalf("lần %d: %+v, %v", i, s, err)
		}
		s.IsActive = false // sửa bản trả về không được làm hỏng đệm
	}
	if inner.finds != 1 {
		t.Errorf("3 lần tra cùng mã phải chỉ hỏi DB 1 lần, hỏi %d", inner.finds)
	}
	if s, _ := repo.FindByTicker(ctx, "HPG"); !s.IsActive {
		t.Error("đệm bị sửa qua con trỏ trả về")
	}

	repo.FindByTicker(ctx, "NOPE")
	repo.FindByTicker(ctx, "NOPE")
	if inner.finds != 3 {
		t.Errorf("mã không tồn tại không được đệm (vừa đăng ký là phải thấy ngay), finds=%d", inner.finds)
	}

	repo.SyncBatch(ctx, nil, "")
	repo.FindByTicker(ctx, "HPG")
	if inner.finds != 4 {
		t.Errorf("đồng bộ danh mục xong phải xoá đệm, finds=%d", inner.finds)
	}

	now = now.Add(2 * time.Minute)
	repo.FindByTicker(ctx, "HPG")
	if inner.finds != 5 {
		t.Errorf("hết TTL phải hỏi lại DB, finds=%d", inner.finds)
	}
}
