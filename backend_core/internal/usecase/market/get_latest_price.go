package market

import (
	"context"
	"errors"
	"fmt"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type GetLatestPriceUsecase struct {
	symbolRepo domain.SymbolRepository
	priceRepo  domain.PriceRepository
}

func NewGetLatestPriceUsecase(symbolRepo domain.SymbolRepository, priceRepo domain.PriceRepository) *GetLatestPriceUsecase {
	return &GetLatestPriceUsecase{symbolRepo: symbolRepo, priceRepo: priceRepo}
}

func (uc *GetLatestPriceUsecase) Handle(ctx context.Context, ticker string) (*domain.Symbol, *domain.Price, error) {
	symbol, err := uc.symbolRepo.FindByTicker(ctx, ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", ticker), err)
	}
	if err != nil {
		return nil, nil, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", ticker), err)
	}

	price, err := uc.priceRepo.FindLatest(ctx, symbol.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, apperror.NotFound(fmt.Sprintf("Chưa có dữ liệu giá cho %s", ticker), err)
	}
	if err != nil {
		return nil, nil, apperror.Internal(fmt.Sprintf("Không đọc được giá mới nhất của %s", ticker), err)
	}
	return symbol, price, nil
}
