package market

import (
	"context"
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

func TestPredictionAccuracy_DaysDefaultAndCap(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ days, want int }{{0, DefaultAccuracyDays}, {3, 3}, {365, MaxAccuracyDays}} {
		repo := &stubPredictionRepo{}
		uc := NewPredictionAccuracyUsecase(&stubSymbolRepo{symbol: &domain.Symbol{ID: "s-btc"}}, repo)
		uc.now = func() time.Time { return now }
		_, used, err := uc.Handle(context.Background(), "BTCUSDT", tc.days)
		if err != nil {
			t.Fatal(err)
		}
		if used != tc.want || !repo.gotSince.Equal(now.AddDate(0, 0, -tc.want)) || !repo.gotNow.Equal(now) {
			t.Errorf("days %d -> dùng %d, khoảng %v..%v; muốn %d ngày", tc.days, used, repo.gotSince, repo.gotNow, tc.want)
		}
	}
}
