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
