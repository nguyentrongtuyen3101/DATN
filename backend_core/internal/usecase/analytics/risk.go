package analytics

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// riskLookback: hồ sơ rủi ro tính từ nến 1 giờ của 30 ngày gần nhất.
const riskLookback = 30 * 24 * time.Hour

// RiskUsecase: chỉ số rủi ro từng mã (độ biến động, sụt giảm lớn nhất, beta / tương quan với thị trường).
// Refresh chạy định kỳ (cron), Get đọc kết quả đã tính.
type RiskUsecase struct {
	symbolRepo domain.SymbolRepository
	repo       domain.AnalysisRepository
	now        func() time.Time
}

func NewRiskUsecase(symbolRepo domain.SymbolRepository, repo domain.AnalysisRepository) *RiskUsecase {
	return &RiskUsecase{symbolRepo: symbolRepo, repo: repo, now: time.Now}
}

func (uc *RiskUsecase) Refresh(ctx context.Context) (int64, error) {
	n, err := uc.repo.RefreshRiskProfiles(ctx, uc.now().Add(-riskLookback))
	if err != nil {
		return 0, apperror.Internal("Không tính được hồ sơ rủi ro", err)
	}
	return n, nil
}

func (uc *RiskUsecase) Get(ctx context.Context, ticker string) (*domain.RiskProfile, error) {
	symbol, err := uc.symbolRepo.FindByTicker(ctx, ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", ticker), err)
	}
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", ticker), err)
	}
	profile, err := uc.repo.FindRiskProfile(ctx, symbol.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound(fmt.Sprintf("Chưa có hồ sơ rủi ro cho %s", ticker), err)
	}
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được hồ sơ rủi ro của %s", ticker), err)
	}
	profile.Symbol = *symbol
	return profile, nil
}
