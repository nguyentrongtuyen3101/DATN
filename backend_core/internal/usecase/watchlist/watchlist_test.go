package watchlist

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type fakeSymbols struct{ domain.SymbolRepository }

func (fakeSymbols) FindByTicker(_ context.Context, ticker string) (*domain.Symbol, error) {
	if ticker == "NOPE" {
		return nil, domain.ErrNotFound
	}
	return &domain.Symbol{ID: "id-" + ticker, Ticker: ticker}, nil
}

type fakeWatchlist struct{ items []domain.Symbol }

func (f *fakeWatchlist) List(context.Context, string) ([]domain.Symbol, error) {
	return append([]domain.Symbol(nil), f.items...), nil
}
func (f *fakeWatchlist) Add(_ context.Context, _ string, symbolID string) error {
	f.items = append(f.items, domain.Symbol{ID: symbolID})
	return nil
}
func (f *fakeWatchlist) Remove(_ context.Context, _ string, symbolID string) error {
	for i, s := range f.items {
		if s.ID == symbolID {
			f.items = append(f.items[:i], f.items[i+1:]...)
		}
	}
	return nil
}

func code(err error) apperror.Code {
	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestWatchlist_AddRemoveAndLimit(t *testing.T) {
	ctx := context.Background()
	repo := &fakeWatchlist{}
	uc := NewUsecase(fakeSymbols{}, repo)

	list, err := uc.Add(ctx, "p1", "HPG")
	if err != nil || len(list) != 1 {
		t.Fatalf("thêm HPG: %v, %v", list, err)
	}
	if list, _ = uc.Add(ctx, "p1", "HPG"); len(list) != 1 {
		t.Errorf("thêm lại mã đã có không được nhân đôi, nhận %d mã", len(list))
	}
	if list, _ = uc.Remove(ctx, "p1", "HPG"); len(list) != 0 {
		t.Errorf("bỏ HPG xong phải rỗng, nhận %d mã", len(list))
	}

	for i := 0; i < domain.MaxWatchlistItems; i++ {
		if _, err := uc.Add(ctx, "p1", fmt.Sprintf("M%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := uc.Add(ctx, "p1", "MORE"); code(err) != apperror.CodeConflict {
		t.Errorf("vượt %d mã phải trả Conflict, nhận %v", domain.MaxWatchlistItems, err)
	}
	if _, err := uc.Add(ctx, "p1", "M0"); err != nil {
		t.Errorf("thêm lại mã đã có khi đầy không được lỗi: %v", err)
	}
	if _, err := uc.Add(ctx, "p1", "NOPE"); code(err) != apperror.CodeNotFound {
		t.Errorf("mã không tồn tại phải trả NotFound, nhận %v", err)
	}
}
