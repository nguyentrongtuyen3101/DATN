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
	DefaultPredictionHours = 24
	MaxPredictionHours     = 7 * 24
)

type GetPredictionsInput struct {
	Ticker string
	// Lấy dự đoán có thời điểm từ (bây giờ - Hours) trở đi: gồm cả dự đoán đã tới hạn để so với giá thật
	Hours int
}

type GetPredictionsUsecase struct {
	symbolRepo     domain.SymbolRepository
	predictionRepo domain.PredictionRepository
	now            func() time.Time
}

func NewGetPredictionsUsecase(symbolRepo domain.SymbolRepository, predictionRepo domain.PredictionRepository) *GetPredictionsUsecase {
	return &GetPredictionsUsecase{symbolRepo: symbolRepo, predictionRepo: predictionRepo, now: time.Now}
}

// Handle trả về dự đoán sắp xếp theo thời điểm dự đoán, cũ -> mới.
func (uc *GetPredictionsUsecase) Handle(ctx context.Context, input GetPredictionsInput) ([]domain.Prediction, error) {
	hours := input.Hours
	if hours <= 0 {
		hours = DefaultPredictionHours
	}
	if hours > MaxPredictionHours {
		hours = MaxPredictionHours
	}

	symbol, err := uc.symbolRepo.FindByTicker(ctx, input.Ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", input.Ticker), err)
	}
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", input.Ticker), err)
	}

	since := uc.now().Add(-time.Duration(hours) * time.Hour)
	predictions, err := uc.predictionRepo.FindRecent(ctx, symbol.ID, since)
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được dự đoán của %s", input.Ticker), err)
	}
	return predictions, nil
}
