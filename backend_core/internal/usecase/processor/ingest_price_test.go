package processor

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type lookupSymbolRepo struct {
	domain.SymbolRepository
	err error
}

func (f *lookupSymbolRepo) FindByTicker(context.Context, string) (*domain.Symbol, error) {
	return nil, f.err
}

// Mã chưa đăng ký -> NotFound (consumer đẩy vào DLQ); lỗi DB -> Internal (consumer requeue).
// Trước đây mọi lỗi đều thành NotFound: thiếu migration làm toàn bộ tick vào DLQ.
func TestIngestPrice_ClassifiesSymbolLookupErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want apperror.Code
	}{
		{"chưa đăng ký", fmt.Errorf("symbol X không tồn tại: %w", domain.ErrNotFound), apperror.CodeNotFound},
		{"lỗi DB", errors.New(`ERROR: column "volume_rank" does not exist`), apperror.CodeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc := NewIngestPriceUsecase(nil, &lookupSymbolRepo{err: tc.err}, nil)
			err := uc.Handle(context.Background(), IngestPriceInput{Symbol: "X", Price: 1, RecordedAt: time.Now()})
			var appErr *apperror.AppError
			if !errors.As(err, &appErr) || appErr.Code != tc.want {
				t.Errorf("lỗi %v, muốn mã %s", err, tc.want)
			}
		})
	}
}

type savePriceRepo struct {
	domain.PriceRepository
	saved int
}

func (r *savePriceRepo) Save(context.Context, *domain.Price) error { r.saved++; return nil }

type activeSymbolRepo struct{ domain.SymbolRepository }

func (activeSymbolRepo) FindByTicker(_ context.Context, ticker string) (*domain.Symbol, error) {
	return &domain.Symbol{ID: "s-" + ticker, Ticker: ticker, IsActive: true}, nil
}

type countingBroadcaster struct{ ticks []domain.PriceTick }

func (b *countingBroadcaster) Publish(t domain.PriceTick) { b.ticks = append(b.ticks, t) }

// Tick cũ (xả hàng đợi tồn / đẩy lại từ DLQ) vẫn lưu nhưng không phát realtime - giá trên web không nháy về quá khứ.
func TestIngestPrice_OnlyBroadcastsFreshTicks(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 30, 0, 0, time.UTC)
	prices, hub := &savePriceRepo{}, &countingBroadcaster{}
	uc := NewIngestPriceUsecase(prices, activeSymbolRepo{}, hub)
	uc.now = func() time.Time { return now }

	for _, at := range []time.Time{now.Add(-30 * time.Second), now.AddDate(0, 0, -6)} {
		if err := uc.Handle(context.Background(), IngestPriceInput{Symbol: "SOLUSDT", Price: 1, RecordedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	if prices.saved != 2 {
		t.Errorf("lưu %d tick, muốn 2 (tick cũ vẫn phải lưu)", prices.saved)
	}
	if len(hub.ticks) != 1 || !hub.ticks[0].RecordedAt.Equal(now.Add(-30*time.Second)) {
		t.Errorf("phát %d tick, muốn đúng 1 tick mới", len(hub.ticks))
	}
}
