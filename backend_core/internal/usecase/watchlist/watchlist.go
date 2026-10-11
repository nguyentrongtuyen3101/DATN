// Package watchlist: danh sách mã yêu thích của người dùng đã đăng nhập.
package watchlist

import (
	"context"
	"errors"
	"fmt"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type Usecase struct {
	symbolRepo    domain.SymbolRepository
	watchlistRepo domain.WatchlistRepository
}

func NewUsecase(symbolRepo domain.SymbolRepository, watchlistRepo domain.WatchlistRepository) *Usecase {
	return &Usecase{symbolRepo: symbolRepo, watchlistRepo: watchlistRepo}
}

func (uc *Usecase) List(ctx context.Context, principalID string) ([]domain.Symbol, error) {
	symbols, err := uc.watchlistRepo.List(ctx, principalID)
	if err != nil {
		return nil, apperror.Internal("Không đọc được danh sách yêu thích", err)
	}
	return symbols, nil
}

// Add thêm mã rồi trả về danh sách mới. Thêm lại mã đã có không tính là vượt giới hạn.
func (uc *Usecase) Add(ctx context.Context, principalID, ticker string) ([]domain.Symbol, error) {
	symbol, err := uc.findSymbol(ctx, ticker)
	if err != nil {
		return nil, err
	}

	current, err := uc.List(ctx, principalID)
	if err != nil {
		return nil, err
	}
	for _, s := range current {
		if s.ID == symbol.ID {
			return current, nil
		}
	}
	if len(current) >= domain.MaxWatchlistItems {
		return nil, apperror.Conflict(
			fmt.Sprintf("Danh sách yêu thích tối đa %d mã, hãy bỏ bớt mã khác", domain.MaxWatchlistItems), nil)
	}

	if err := uc.watchlistRepo.Add(ctx, principalID, symbol.ID); err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không thêm được %s vào danh sách yêu thích", ticker), err)
	}
	return uc.List(ctx, principalID)
}

// Remove bỏ mã rồi trả về danh sách mới (mã không có trong danh sách: không lỗi).
func (uc *Usecase) Remove(ctx context.Context, principalID, ticker string) ([]domain.Symbol, error) {
	symbol, err := uc.findSymbol(ctx, ticker)
	if err != nil {
		return nil, err
	}
	if err := uc.watchlistRepo.Remove(ctx, principalID, symbol.ID); err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không bỏ được %s khỏi danh sách yêu thích", ticker), err)
	}
	return uc.List(ctx, principalID)
}

func (uc *Usecase) findSymbol(ctx context.Context, ticker string) (*domain.Symbol, error) {
	symbol, err := uc.symbolRepo.FindByTicker(ctx, ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", ticker), err)
	}
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", ticker), err)
	}
	return symbol, nil
}
