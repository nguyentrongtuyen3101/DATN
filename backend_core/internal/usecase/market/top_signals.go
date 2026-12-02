package market

import (
	"context"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	DefaultTopSignals = 8
	MaxTopSignals     = 30
	// Bỏ dự đoán tạo quá lâu (ML service ngừng chạy): cổ phiếu dự đoán cuối phiên vẫn còn hiệu lực tới sáng hôm sau
	signalMaxAge = 24 * time.Hour
)

// TopSignalsUsecase: "Tín hiệu AI" trang chủ - các mã có dự đoán còn hiệu lực chênh lệch mạnh nhất so với giá hiện tại.
type TopSignalsUsecase struct {
	predictionRepo domain.PredictionRepository
	now            func() time.Time
}

func NewTopSignalsUsecase(predictionRepo domain.PredictionRepository) *TopSignalsUsecase {
	return &TopSignalsUsecase{predictionRepo: predictionRepo, now: time.Now}
}

func (uc *TopSignalsUsecase) Handle(ctx context.Context, limit int) ([]domain.PredictionSignal, error) {
	if limit <= 0 {
		limit = DefaultTopSignals
	}
	if limit > MaxTopSignals {
		limit = MaxTopSignals
	}
	now := uc.now()
	signals, err := uc.predictionRepo.TopSignals(ctx, now, now.Add(-signalMaxAge), limit)
	if err != nil {
		return nil, apperror.Internal("Không lấy được tín hiệu dự đoán", err)
	}
	return signals, nil
}
