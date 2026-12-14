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
	// From xa nhất cho phép: biểu đồ cổ phiếu 300 nến 5 phút có thể trải ~2 tuần khi nghỉ lễ dài (Tết)
	MaxPredictionLookback = 31 * 24 * time.Hour
)

type GetPredictionsInput struct {
	Ticker string
	// Lấy dự đoán có thời điểm từ (bây giờ - Hours) trở đi: gồm cả dự đoán đã tới hạn để so với giá thật
	Hours int
	// Có From thì bỏ qua Hours: lấy từ From trở đi (biểu đồ truyền thời điểm nến đầu tiên đang hiện,
	// không phụ thuộc bây giờ - cổ phiếu sau cuối tuần/nghỉ lễ vẫn đủ dự đoán cho các nến cũ)
	From *time.Time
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

	now := uc.now()
	since := now.Add(-time.Duration(hours) * time.Hour)
	if input.From != nil {
		since = *input.From
		if oldest := now.Add(-MaxPredictionLookback); since.Before(oldest) {
			since = oldest
		}
	}
	predictions, err := uc.predictionRepo.FindRecent(ctx, symbol.ID, since)
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được dự đoán của %s", input.Ticker), err)
	}
	return predictions, nil
}
