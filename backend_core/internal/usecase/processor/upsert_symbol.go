package processor

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// UpsertSymbolInput là input sạch cho usecase - tầng delivery tự map DTO sang đây.
type UpsertSymbolInput struct {
	Ticker    string
	Name      string
	AssetType string
	Exchange  string
}

type UpsertSymbolUsecase struct {
	symbolRepo domain.SymbolRepository
}

func NewUpsertSymbolUsecase(symbolRepo domain.SymbolRepository) *UpsertSymbolUsecase {
	return &UpsertSymbolUsecase{symbolRepo: symbolRepo}
}

// Handle xử lý 1 symbol - tạo mới nếu chưa có (ID mới), giữ nguyên ID cũ nếu đã tồn tại.
func (uc *UpsertSymbolUsecase) Handle(ctx context.Context, input UpsertSymbolInput) error {
	if input.Ticker == "" {
		return apperror.Invalid("Bỏ qua: ticker rỗng", nil)
	}

	id := uuid.New().String()

	// Nếu symbol đã tồn tại, giữ nguyên ID cũ - tránh phá vỡ symbol_id đang
	// được tham chiếu (logic) từ prices/candles/predictions.
	existing, err := uc.symbolRepo.FindByTicker(ctx, input.Ticker)
	if err == nil && existing != nil {
		id = existing.ID
	}

	symbol := &domain.Symbol{
		ID:        id,
		Ticker:    input.Ticker,
		Name:      input.Name,
		AssetType: input.AssetType,
		Exchange:  input.Exchange,
		IsActive:  true,
	}

	if err := uc.symbolRepo.Upsert(ctx, symbol); err != nil {
		return apperror.Internal(fmt.Sprintf("Không upsert được symbol %s", input.Ticker), err)
	}

	return nil
}
