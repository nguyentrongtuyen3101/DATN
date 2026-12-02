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
	DefaultAccuracyDays = 7
	MaxAccuracyDays     = 30
)

// PredictionAccuracyUsecase: kiểm chứng dự đoán đã tới hạn của 1 mã trong N ngày gần nhất so với giá thật.
type PredictionAccuracyUsecase struct {
	symbolRepo     domain.SymbolRepository
	predictionRepo domain.PredictionRepository
	now            func() time.Time
}

func NewPredictionAccuracyUsecase(symbolRepo domain.SymbolRepository, predictionRepo domain.PredictionRepository) *PredictionAccuracyUsecase {
	return &PredictionAccuracyUsecase{symbolRepo: symbolRepo, predictionRepo: predictionRepo, now: time.Now}
}

func (uc *PredictionAccuracyUsecase) Handle(ctx context.Context, ticker string, days int) (*domain.PredictionAccuracy, int, error) {
	if days <= 0 {
		days = DefaultAccuracyDays
	}
	days = min(days, MaxAccuracyDays)

	symbol, err := uc.symbolRepo.FindByTicker(ctx, ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, 0, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", ticker), err)
	}
	if err != nil {
		return nil, 0, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", ticker), err)
	}
	now := uc.now()
	acc, err := uc.predictionRepo.Accuracy(ctx, symbol.ID, now.AddDate(0, 0, -days), now)
	if err != nil {
		return nil, 0, apperror.Internal("Không tính được độ chính xác dự đoán", err)
	}
	return acc, days, nil
}
