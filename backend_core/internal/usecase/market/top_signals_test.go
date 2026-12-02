package market

import (
	"context"
	"testing"
	"time"
)

func TestTopSignals_LimitDefaultsCapAndWindow(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct{ limit, want int }{{0, DefaultTopSignals}, {5, 5}, {1000, MaxTopSignals}}
	for _, tc := range cases {
		repo := &stubPredictionRepo{}
		uc := NewTopSignalsUsecase(repo)
		uc.now = func() time.Time { return now }
		if _, err := uc.Handle(context.Background(), tc.limit); err != nil {
			t.Fatal(err)
		}
		if repo.gotLimit != tc.want {
			t.Errorf("limit %d -> repo nhận %d, muốn %d", tc.limit, repo.gotLimit, tc.want)
		}
		if !repo.gotNow.Equal(now) || !repo.gotCreatedSince.Equal(now.Add(-signalMaxAge)) {
			t.Errorf("khoảng thời gian sai: now=%v since=%v", repo.gotNow, repo.gotCreatedSince)
		}
	}
}
