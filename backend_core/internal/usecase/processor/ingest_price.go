package processor

import (
	"context"
	"errors"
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
	Open       *float64
	High       *float64
	Low        *float64
	Volume     float64
	Source     string
	RecordedAt time.Time
}

// LiveTickMaxAge: tick cũ hơn chừng này vẫn lưu nhưng không phát realtime - lúc xả hàng đợi tồn sau sự cố hay
// đẩy lại tick từ DLQ, phát tick cũ làm giá trên web nháy về giá của vài giờ / vài ngày trước.
const LiveTickMaxAge = 2 * time.Minute

type IngestPriceUsecase struct {
	priceRepo   domain.PriceRepository
	symbolRepo  domain.SymbolRepository
	broadcaster domain.PriceBroadcaster // có thể nil: không phát realtime
	now         func() time.Time
}

func NewIngestPriceUsecase(
	priceRepo domain.PriceRepository,
	symbolRepo domain.SymbolRepository,
	broadcaster domain.PriceBroadcaster,
) *IngestPriceUsecase {
	return &IngestPriceUsecase{priceRepo: priceRepo, symbolRepo: symbolRepo, broadcaster: broadcaster, now: time.Now}
}

func (uc *IngestPriceUsecase) Handle(ctx context.Context, input IngestPriceInput) error {
	symbol, err := uc.symbolRepo.FindByTicker(ctx, input.Symbol)
	if errors.Is(err, domain.ErrNotFound) {
		return apperror.NotFound(fmt.Sprintf("Symbol %s chưa được đăng ký trong hệ thống", input.Symbol), err)
	}
	if err != nil {
		// Lỗi DB (mất kết nối, thiếu migration...) -> Internal để consumer requeue thay vì đẩy thẳng vào DLQ
		return apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", input.Symbol), err)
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
		Open:       input.Open,
		High:       input.High,
		Low:        input.Low,
		Volume:     input.Volume,
		Source:     input.Source,
		RecordedAt: input.RecordedAt,
	}

	if err := uc.priceRepo.Save(ctx, price); err != nil {
		return apperror.Internal("Không lưu được price", err)
	}

	// Lưu xong mới phát: client nhận được tick thì tải lại từ API cũng thấy đúng giá đó
	if uc.broadcaster != nil && uc.now().Sub(price.RecordedAt) <= LiveTickMaxAge {
		uc.broadcaster.Publish(domain.PriceTick{
			Ticker:     symbol.Ticker,
			Price:      price.Price,
			Open:       price.Open,
			High:       price.High,
			Low:        price.Low,
			Volume:     price.Volume,
			Source:     price.Source,
			RecordedAt: price.RecordedAt,
		})
	}
	return nil
}
