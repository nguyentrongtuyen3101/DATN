package market

import (
	"context"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	DefaultTopSymbols = 10
	MaxTopSymbols     = 50
)

type TopSymbolsInput struct {
	AssetType string
	Limit     int
}

// TopSymbolsUsecase: mã nổi bật theo giá trị giao dịch phiên gần nhất (trang chủ: cổ phiếu nổi bật).
// Chỉ số không hỗ trợ: volume của chỉ số là khối lượng lũy kế, nhân với điểm số không ra giá trị giao dịch.
type TopSymbolsUsecase struct {
	symbolRepo domain.SymbolRepository
}

func NewTopSymbolsUsecase(symbolRepo domain.SymbolRepository) *TopSymbolsUsecase {
	return &TopSymbolsUsecase{symbolRepo: symbolRepo}
}

func (uc *TopSymbolsUsecase) Handle(ctx context.Context, input TopSymbolsInput) ([]domain.Symbol, error) {
	if input.AssetType != domain.AssetTypeStock && input.AssetType != domain.AssetTypeCrypto {
		return nil, apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
			{Field: "asset_type", Message: "Chỉ hỗ trợ stock hoặc crypto"},
		})
	}
	limit := input.Limit
	if limit <= 0 {
		limit = DefaultTopSymbols
	}
	if limit > MaxTopSymbols {
		limit = MaxTopSymbols
	}

	symbols, err := uc.symbolRepo.TopByTradingValue(ctx, input.AssetType, limit)
	if err != nil {
		return nil, apperror.Internal("Không lấy được danh sách mã nổi bật", err)
	}
	return symbols, nil
}
