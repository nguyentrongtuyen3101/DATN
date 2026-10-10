package market

import (
	"context"
	"strings"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// ListSymbolsInput: các bộ lọc để trống = không lọc.
type ListSymbolsInput struct {
	AssetType string // stock, crypto, index
	Exchange  string // HOSE, HNX, UPCOM, binance
}

type ListSymbolsUsecase struct {
	symbolRepo domain.SymbolRepository
}

func NewListSymbolsUsecase(symbolRepo domain.SymbolRepository) *ListSymbolsUsecase {
	return &ListSymbolsUsecase{symbolRepo: symbolRepo}
}

// Handle trả về các symbol đang theo dõi, xếp theo hạng khối lượng rồi tới mã (thứ tự của repository).
// Lọc trong bộ nhớ vì tổng số chỉ khoảng 2000 dòng.
func (uc *ListSymbolsUsecase) Handle(ctx context.Context, input ListSymbolsInput) ([]domain.Symbol, error) {
	symbols, err := uc.symbolRepo.FindAllActive(ctx)
	if err != nil {
		return nil, apperror.Internal("Không lấy được danh sách symbol", err)
	}

	filtered := make([]domain.Symbol, 0, len(symbols))
	for _, s := range symbols {
		if input.AssetType != "" && !strings.EqualFold(s.AssetType, input.AssetType) {
			continue
		}
		if input.Exchange != "" && !strings.EqualFold(s.Exchange, input.Exchange) {
			continue
		}
		filtered = append(filtered, s)
	}
	return filtered, nil
}
