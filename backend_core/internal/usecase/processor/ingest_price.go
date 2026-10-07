package processor

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// IngestPriceInput là input SẠCH cho usecase - không còn json tag, không biết gì về RabbitMQ/HTTP.
type IngestPriceInput struct {
	Symbol     string
	Price      float64
	Volume     float64
	Source     string
	RecordedAt time.Time
}

type IngestPriceUsecase struct {
	priceRepo  domain.PriceRepository
	symbolRepo domain.SymbolRepository
}

func NewIngestPriceUsecase(priceRepo domain.PriceRepository, symbolRepo domain.SymbolRepository) *IngestPriceUsecase {
	return &IngestPriceUsecase{priceRepo: priceRepo, symbolRepo: symbolRepo}
}

func (uc *IngestPriceUsecase) Handle(ctx context.Context, input IngestPriceInput) error {
	symbol, err := uc.symbolRepo.FindByTicker(ctx, input.Symbol)
	if err != nil {
		return apperror.NotFound(fmt.Sprintf("Symbol %s chưa được đăng ký trong hệ thống", input.Symbol), err)
	}

	if !symbol.IsActive {
		return apperror.Invalid(fmt.Sprintf("Symbol %s đang bị tắt theo dõi", input.Symbol), nil)
	}

	if input.Price <= 0 {
		return apperror.Invalid(fmt.Sprintf("Giá không hợp lệ: %.2f", input.Price), nil)
	}

	price := &domain.Price{
		ID:         uuid.New().String(),
		SymbolID:   symbol.ID,
		Price:      input.Price,
		Volume:     input.Volume,
		Source:     input.Source,
		RecordedAt: input.RecordedAt,
	}

	if err := uc.priceRepo.Save(ctx, price); err != nil {
		return apperror.Internal("Không lưu được price", err)
	}
	return nil
}
