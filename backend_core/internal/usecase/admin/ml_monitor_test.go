package admin

import (
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

func fp(v float64) *float64 { return &v }

func codes(ws []MLWarning) map[string]string {
	out := map[string]string{}
	for _, w := range ws {
		out[w.Code] = w.Level
	}
	return out
}

var mlNow = time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC) // 10:00 giờ VN, thứ Tư

func goodModel() *domain.MLModelInfo {
	return &domain.MLModelInfo{
		TrainedAt: mlNow.Add(-2 * time.Hour),
		DataFrom:  mlNow.AddDate(0, 0, -40), DataTo: mlNow,
		Metrics:           domain.MLMetrics{DirAcc: fp(0.55), Skill: fp(0.01), Coverage: fp(0.79)},
		Folds:             []domain.MLFold{{DirAcc: fp(0.54)}, {DirAcc: fp(0.56)}},
		FeatureImportance: map[string]float64{"r_12": 0.3, "rsi_14": 0.3, "tod_sin": 0.1, "dow": 0.05, "vol_48": 0.25},
	}
}

func TestEvaluateML_GoodModelHasNoWarnings(t *testing.T) {
	last := mlNow.Add(-2 * time.Minute)
	ws := EvaluateML("crypto", goodModel(), []domain.ModelTrainingRun{{Status: domain.TrainStatusPromoted}},
		domain.PredictionActivity{LastCreatedAt: &last}, mlNow, true, DefaultMLRules)
	if len(ws) != 0 || MLHealth(ws) != MLLevelGood {
		t.Fatalf("mô hình tốt không được có cảnh báo, nhận %+v", ws)
	}
}

func TestEvaluateML_BadModel(t *testing.T) {
	m := goodModel()
	m.Metrics = domain.MLMetrics{DirAcc: fp(0.49), Skill: fp(-0.02), Coverage: fp(0.6)}
	m.FeatureImportance = map[string]float64{"tod_sin": 0.3, "tod_cos": 0.2, "dow": 0.1, "r_1": 0.4}
	m.Folds = []domain.MLFold{{DirAcc: fp(0.45)}, {DirAcc: fp(0.62)}}
	m.TrainedAt = mlNow.Add(-50 * time.Hour)
	m.DataFrom = mlNow.AddDate(0, 0, -6)
	msg := "chỉ có 44 mẫu"
	ws := EvaluateML("crypto", m, []domain.ModelTrainingRun{{Status: domain.TrainStatusNotEnoughData, Message: &msg}},
		domain.PredictionActivity{}, mlNow, true, DefaultMLRules)

	got := codes(ws)
	want := map[string]string{
		"last_run_not_enough_data": MLLevelWarning,
		"dir_below_random":         MLLevelCritical,
		"skill_not_positive":       MLLevelWarning,
		"coverage_off":             MLLevelWarning,
		"calendar_heavy":           MLLevelWarning,
		"unstable_folds":           MLLevelInfo,
		"little_data":              MLLevelInfo,
		"stale_model":              MLLevelWarning,
		"no_recent_predictions":    MLLevelCritical,
	}
	for code, level := range want {
		if got[code] != level {
			t.Errorf("%s: mức %q, muốn %q (tất cả: %v)", code, got[code], level, got)
		}
	}
	if len(got) != len(want) || MLHealth(ws) != MLLevelCritical {
		t.Errorf("thừa / thiếu cảnh báo: %v", got)
	}
}

func TestEvaluateML_DirectionMustBeatOneSidedGuess(t *testing.T) {
	m := goodModel()
	// 55% đúng chiều nhưng đoán "luôn giảm" cũng được 54,5% -> chưa học được gì ngoài xu hướng
	m.Metrics.DirBaseline = fp(0.545)
	if got := codes(EvaluateML("crypto", m, nil, domain.PredictionActivity{}, mlNow, false, DefaultMLRules)); got["dir_no_edge"] != MLLevelWarning {
		t.Errorf("không hơn cách đoán 1 chiều phải cảnh báo: %v", got)
	}
	m.Metrics.DirBaseline = fp(0.51)
	if got := codes(EvaluateML("crypto", m, nil, domain.PredictionActivity{}, mlNow, false, DefaultMLRules)); got["dir_no_edge"] != "" {
		t.Errorf("hơn cách đoán 1 chiều 4 điểm thì không cảnh báo: %v", got)
	}
}

func TestEvaluateML_LittleDataCountsDaysWithData(t *testing.T) {
	m := goodModel() // from -> to 40 ngày
	m.DataDays = 10  // nhưng chỉ 10 ngày có dữ liệu (quãng giữa collector tắt)
	if got := codes(EvaluateML("crypto", m, nil, domain.PredictionActivity{}, mlNow, false, DefaultMLRules)); got["little_data"] != MLLevelInfo {
		t.Errorf("10 ngày có dữ liệu < 14 phải báo ít dữ liệu: %v", got)
	}
}

func TestEvaluateML_NoModelAndMarketHours(t *testing.T) {
	if got := codes(EvaluateML("stock", nil, nil, domain.PredictionActivity{}, mlNow, true, DefaultMLRules)); got["no_model"] != MLLevelCritical {
		t.Errorf("chưa có mô hình phải nghiêm trọng: %v", got)
	}
	// Cổ phiếu ngoài giờ giao dịch: không có dự đoán mới là bình thường
	if got := codes(EvaluateML("stock", goodModel(), nil, domain.PredictionActivity{}, mlNow, false, DefaultMLRules)); got["no_recent_predictions"] != "" {
		t.Errorf("ngoài giờ không được cảnh báo ngừng dự đoán: %v", got)
	}
	if got := codes(EvaluateML("stock", goodModel(), nil, domain.PredictionActivity{}, mlNow, true, DefaultMLRules)); got["no_recent_predictions"] != MLLevelWarning {
		t.Errorf("trong giờ mà không dự đoán phải cảnh báo: %v", got)
	}
	// Mô hình cũ chưa có khoảng dự đoán
	m := goodModel()
	m.Metrics.Coverage = nil
	if got := codes(EvaluateML("index", m, nil, domain.PredictionActivity{}, mlNow, false, DefaultMLRules)); got["no_interval"] != MLLevelInfo {
		t.Errorf("thiếu khoảng dự đoán: %v", got)
	}
}

func TestVNMarketOpen(t *testing.T) {
	cases := map[string]bool{
		"2026-12-02T09:20:00+07:00": true,  // thứ Tư sáng
		"2026-12-02T12:00:00+07:00": false, // nghỉ trưa
		"2026-12-02T14:40:00+07:00": false, // ATC
		"2026-12-05T10:00:00+07:00": false, // thứ Bảy
	}
	for s, want := range cases {
		at, _ := time.Parse(time.RFC3339, s)
		if got := vnMarketOpen(at); got != want {
			t.Errorf("%s: %v, muốn %v", s, got, want)
		}
	}
}
