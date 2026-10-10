package maintenance

import (
	"context"
	"testing"
	"time"
)

type deleteCall struct {
	symbolID, timeframe string // timeframe rỗng = prices
	before              time.Time
}

type fakeRetentionRepo struct {
	ids   []string
	calls []deleteCall
}

func (f *fakeRetentionRepo) ListSymbolIDs(context.Context) ([]string, error) { return f.ids, nil }

func (f *fakeRetentionRepo) DeletePricesBefore(_ context.Context, id string, before time.Time) (int64, error) {
	f.calls = append(f.calls, deleteCall{id, "", before})
	return 10, nil
}

func (f *fakeRetentionRepo) DeleteCandlesBefore(_ context.Context, id, tf string, before time.Time) (int64, error) {
	f.calls = append(f.calls, deleteCall{id, tf, before})
	return 1, nil
}

const day = 24 * time.Hour

func TestPurgeOldData_DeletesPerSymbolWithCutoffs(t *testing.T) {
	repo := &fakeRetentionRepo{ids: []string{"a", "b"}}
	uc := NewPurgeOldDataUsecase(repo, RetentionPolicy{
		Prices:  30 * day,
		Candles: map[string]time.Duration{"1m": 90 * day, "5m": 365 * day, "1h": 0}, // 0 = giữ mãi
	})
	now := time.Date(2026, 10, 10, 3, 0, 0, 0, time.UTC)
	uc.now = func() time.Time { return now }

	res, err := uc.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.calls) != 6 { // 2 mã x (prices + 1m + 5m)
		t.Fatalf("có %d lần xoá, muốn 6: %+v", len(repo.calls), repo.calls)
	}
	want := map[string]time.Time{"": now.Add(-30 * day), "1m": now.Add(-90 * day), "5m": now.Add(-365 * day)}
	for _, c := range repo.calls {
		if c.timeframe == "1h" {
			t.Errorf("khung 1h giữ mãi nhưng vẫn bị xoá")
		}
		if !c.before.Equal(want[c.timeframe]) {
			t.Errorf("mốc xoá %q = %s, muốn %s", c.timeframe, c.before, want[c.timeframe])
		}
	}
	if res.Prices != 20 || res.Candles["1m"] != 2 || res.Total() != 24 {
		t.Errorf("kết quả %+v, tổng %d", res, res.Total())
	}
}

func TestPurgeOldData_ClampsTooShortRetention(t *testing.T) {
	uc := NewPurgeOldDataUsecase(&fakeRetentionRepo{}, RetentionPolicy{
		Prices:  time.Hour,
		Candles: map[string]time.Duration{"1m": time.Hour, "5m": time.Hour},
	})
	p := uc.Policy()
	if p.Prices != minRetention || p.Candles["1m"] != minRetention {
		t.Errorf("tick / nến 1m phải được nâng lên %s, nhận %+v", minRetention, p)
	}
	if p.Candles["5m"] != time.Hour {
		t.Errorf("nến 5m không phải khung gốc nên giữ nguyên, nhận %s", p.Candles["5m"])
	}
}

func TestPurgeOldData_KeepForeverDoesNothing(t *testing.T) {
	repo := &fakeRetentionRepo{ids: []string{"a"}}
	if _, err := NewPurgeOldDataUsecase(repo, RetentionPolicy{}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repo.calls) != 0 {
		t.Errorf("không cấu hình thời gian giữ thì không được xoá gì, nhận %+v", repo.calls)
	}
}
