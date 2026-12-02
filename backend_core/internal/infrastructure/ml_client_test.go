package infrastructure

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMLServiceClient_CurrentModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{
			"crypto": {"model_name": "xgb-crypto-1", "trained_at": "2026-12-01T16:00:50+00:00", "horizon": 12, "timeframe": "5m",
				"data": {"rows": 100, "symbols": 3, "from": "2026-10-11 07:10:00+00:00", "to": "2026-10-17 00:25:00+00:00"},
				"metrics": {"n": 50, "dir_acc": 0.538, "skill": null, "corr": -0.003},
				"folds": [{"fold": 1, "dir_acc": 0.59, "skill": 0.01, "coverage": null, "n": 20}],
				"feature_importance": {"tod_cos": 0.23, "r_1": 0.1}},
			"stock": null
		}`))
	}))
	defer srv.Close()

	models, err := NewMLServiceClient(srv.URL + "/").CurrentModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c := models["crypto"]
	if c == nil || c.ModelName != "xgb-crypto-1" || c.Horizon != 12 || c.Rows != 100 || c.TrainedAt.IsZero() || c.DataFrom.IsZero() {
		t.Fatalf("đọc sai mô hình crypto: %+v", c)
	}
	if c.Metrics.DirAcc == nil || *c.Metrics.DirAcc != 0.538 || c.Metrics.Skill != nil || c.Metrics.TestSamples != 50 {
		t.Errorf("chỉ số sai: %+v", c.Metrics)
	}
	if len(c.Folds) != 1 || c.Folds[0].Coverage != nil || c.FeatureImportance["tod_cos"] != 0.23 {
		t.Errorf("lượt kiểm tra / độ quan trọng sai: %+v", c)
	}
	if v, ok := models["stock"]; !ok || v != nil {
		t.Errorf("stock chưa có mô hình phải là nil")
	}
}
