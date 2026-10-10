package market

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	DefaultCandleLimit = 200
	MaxCandleLimit     = 1000
)

// GetCandlesInput: có From thì lấy theo khoảng [From, To), không thì lấy Limit nến mới nhất.
type GetCandlesInput struct {
	Ticker    string
	Timeframe string
	Limit     int
	From      *time.Time
	To        *time.Time // nil = tới hiện tại
}

type GetCandlesUsecase struct {
	symbolRepo domain.SymbolRepository
	candleRepo domain.CandleRepository
}

func NewGetCandlesUsecase(symbolRepo domain.SymbolRepository, candleRepo domain.CandleRepository) *GetCandlesUsecase {
	return &GetCandlesUsecase{symbolRepo: symbolRepo, candleRepo: candleRepo}
}

// Handle trả về nến sắp xếp cũ -> mới.
func (uc *GetCandlesUsecase) Handle(ctx context.Context, input GetCandlesInput) ([]domain.Candle, error) {
	tf, ok := domain.ParseTimeframe(input.Timeframe)
	if !ok {
		return nil, apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
			{Field: "tf", Message: "Chỉ hỗ trợ 1m, 5m, 1h, 1d"},
		})
	}

	limit := input.Limit
	if limit <= 0 {
		limit = DefaultCandleLimit
	}
	if limit > MaxCandleLimit {
		limit = MaxCandleLimit
	}

	symbol, err := uc.symbolRepo.FindByTicker(ctx, input.Ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", input.Ticker), err)
	}
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", input.Ticker), err)
	}

	var candles []domain.Candle
	if input.From != nil {
		to := time.Now()
		if input.To != nil {
			to = *input.To
		}
		if !to.After(*input.From) {
			return nil, apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
				{Field: "to", Message: "Phải sau from"},
			})
		}
		candles, err = uc.candleRepo.FindRange(ctx, symbol.ID, tf.Name, *input.From, to)
		// Khoảng thời gian dài có thể ra rất nhiều nến -> giữ limit nến cuối để response không phình
		if err == nil && len(candles) > limit {
			candles = candles[len(candles)-limit:]
		}
	} else {
		candles, err = uc.candleRepo.FindLatest(ctx, symbol.ID, tf.Name, limit)
	}
	if err != nil {
		return nil, apperror.Internal("Không lấy được dữ liệu nến", err)
	}
	return candles, nil
}
