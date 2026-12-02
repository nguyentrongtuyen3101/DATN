package postgres

import (
	"testing"
	"time"
)

func TestMLMonitorRepository_RecentTrainingRuns(t *testing.T) {
	fx := newCandleFixture(t)
	repo := NewMLMonitorRepository(fx.pool)
	t.Cleanup(func() { fx.pool.Exec(fx.ctx, "DELETE FROM model_training_runs WHERE asset IN ('t-a', 't-b')") })

	insert := func(asset, status string, ago time.Duration, metrics, data any) {
		t.Helper()
		at := time.Now().Add(-ago)
		if _, err := fx.pool.Exec(fx.ctx, `INSERT INTO model_training_runs (asset, status, started_at, finished_at, metrics, data)
			VALUES ($1, $2, $3, $3, $4, $5)`, asset, status, at, metrics, data); err != nil {
			t.Fatal(err)
		}
	}
	insert("t-a", "promoted", 3*time.Hour, `{"dir_acc": 0.53, "skill": 0.01}`, `{"rows": 100, "symbols": 5}`)
	insert("t-a", "kept_old", 2*time.Hour, `{"dir_acc": 0.51, "skill": null}`, nil)
	insert("t-a", "not_enough_data", time.Hour, nil, nil)
	insert("t-b", "failed", time.Hour, nil, nil)

	runs, err := repo.RecentTrainingRuns(fx.ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	var a, b int
	for _, r := range runs {
		switch r.Asset {
		case "t-a":
			a++
		case "t-b":
			b++
		}
	}
	if a != 2 || b != 1 {
		t.Fatalf("mỗi loại tối đa 2 lần gần nhất: t-a %d, t-b %d", a, b)
	}
	for _, r := range runs {
		if r.Asset == "t-a" && r.Status == "kept_old" && (r.DirAcc == nil || *r.DirAcc != 0.51 || r.Skill != nil) {
			t.Errorf("đọc chỉ số từ JSONB sai: %+v", r)
		}
	}
	if _, err := repo.PredictionActivity(fx.ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
}
