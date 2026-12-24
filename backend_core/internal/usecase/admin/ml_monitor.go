package admin

import (
	"context"
	"math"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// Mức cảnh báo, tăng dần; Health của 1 mô hình = mức cao nhất trong các cảnh báo (không có = good).
const (
	MLLevelGood     = "good"
	MLLevelInfo     = "info"
	MLLevelWarning  = "warning"
	MLLevelCritical = "critical"
)

var mlLevelRank = map[string]int{MLLevelGood: 0, MLLevelInfo: 1, MLLevelWarning: 2, MLLevelCritical: 3}

// MLWarning: 1 dấu hiệu cần chú ý. Code để giao diện dịch thành câu giải thích, Params là số liệu đi kèm.
type MLWarning struct {
	Level  string
	Code   string
	Params map[string]any
}

// MLAssets: loại tài sản có mô hình, theo thứ tự hiển thị.
var MLAssets = []string{domain.AssetTypeCrypto, domain.AssetTypeStock, domain.AssetTypeIndex}

// MLRules: ngưỡng đánh giá mô hình. Dự đoán giá ngắn hạn rất khó: đúng chiều 52-55% đã là khá.
type MLRules struct {
	WeakDirAcc       float64 // đúng chiều dưới mức này (nhưng >= 50%) = yếu
	MinDirEdge       float64 // đúng chiều phải hơn cách đoán "luôn theo chiều chiếm đa số lúc train" ít nhất chừng này, không = chỉ đi theo xu hướng cũ
	CoverageMin      float64 // khoảng 80% phủ ngoài [min, max] = khoảng chưa chuẩn
	CoverageMax      float64
	CalendarShare    float64 // đặc trưng giờ / thứ chiếm >= tỉ lệ này độ quan trọng = dấu hiệu học thuộc
	UnstableSpread   float64 // chênh lệch đúng chiều giữa các lượt kiểm tra >= mức này = chưa ổn định
	MinDataDays      map[string]float64
	StaleAfter       time.Duration // mô hình cũ hơn = job train hằng đêm có vấn đề
	PredictionsStale time.Duration // không có dự đoán mới lâu hơn = ML service ngừng dự đoán
}

var DefaultMLRules = MLRules{
	WeakDirAcc:     0.52,
	MinDirEdge:     0.01,
	CoverageMin:    0.70,
	CoverageMax:    0.90,
	CalendarShare:  0.40,
	UnstableSpread: 0.10,
	// Crypto 24/7: 2 tuần; chứng khoán: ~20 phiên ~ 4 tuần lịch
	MinDataDays:      map[string]float64{domain.AssetTypeCrypto: 14, domain.AssetTypeStock: 28, domain.AssetTypeIndex: 28},
	StaleAfter:       36 * time.Hour,
	PredictionsStale: 30 * time.Minute,
}

var calendarFeatures = []string{"tod_sin", "tod_cos", "dow"}

// EvaluateML đánh giá 1 mô hình: model nil = chưa có; runs mới -> cũ; marketOpen: thị trường của loại tài sản
// này đang giao dịch (ngoài giờ thì cổ phiếu / chỉ số không có dự đoán là bình thường).
func EvaluateML(asset string, model *domain.MLModelInfo, runs []domain.ModelTrainingRun,
	activity domain.PredictionActivity, now time.Time, marketOpen bool, rules MLRules) []MLWarning {
	var out []MLWarning
	add := func(level, code string, params map[string]any) {
		out = append(out, MLWarning{Level: level, Code: code, Params: params})
	}

	if len(runs) > 0 {
		switch last := runs[0]; last.Status {
		case domain.TrainStatusFailed:
			add(MLLevelCritical, "last_run_failed", map[string]any{"at": last.FinishedAt, "message": deref(last.Message)})
		case domain.TrainStatusNotEnoughData:
			add(MLLevelWarning, "last_run_not_enough_data", map[string]any{"at": last.FinishedAt, "message": deref(last.Message)})
		case domain.TrainStatusKeptOld:
			add(MLLevelInfo, "last_run_kept_old", map[string]any{"at": last.FinishedAt})
		}
	}

	if model == nil {
		add(MLLevelCritical, "no_model", nil)
		return out
	}

	m := model.Metrics
	if m.DirAcc != nil {
		switch {
		case *m.DirAcc < 0.5:
			add(MLLevelCritical, "dir_below_random", map[string]any{"dirAcc": *m.DirAcc})
		case *m.DirAcc < rules.WeakDirAcc:
			add(MLLevelWarning, "dir_weak", map[string]any{"dirAcc": *m.DirAcc, "target": rules.WeakDirAcc})
		}
		// Đoán "luôn giảm" trong giai đoạn giá giảm cũng đạt 52%+: so với mức đó mới biết mô hình có học được gì
		if m.DirBaseline != nil && *m.DirAcc >= 0.5 && *m.DirAcc-*m.DirBaseline < rules.MinDirEdge {
			add(MLLevelWarning, "dir_no_edge", map[string]any{"dirAcc": *m.DirAcc, "baseline": *m.DirBaseline})
		}
	}
	if m.Skill != nil && *m.Skill <= 0 {
		add(MLLevelWarning, "skill_not_positive", map[string]any{"skill": *m.Skill})
	}
	if m.Coverage == nil {
		add(MLLevelInfo, "no_interval", nil)
	} else if *m.Coverage < rules.CoverageMin || *m.Coverage > rules.CoverageMax {
		add(MLLevelWarning, "coverage_off", map[string]any{"coverage": *m.Coverage})
	}

	var total, calendar float64
	for name, v := range model.FeatureImportance {
		total += v
		for _, c := range calendarFeatures {
			if name == c {
				calendar += v
			}
		}
	}
	if total > 0 && calendar/total >= rules.CalendarShare {
		add(MLLevelWarning, "calendar_heavy", map[string]any{"share": calendar / total})
	}

	lo, hi := math.Inf(1), math.Inf(-1)
	for _, f := range model.Folds {
		if f.DirAcc != nil {
			lo, hi = math.Min(lo, *f.DirAcc), math.Max(hi, *f.DirAcc)
		}
	}
	if hi-lo >= rules.UnstableSpread {
		add(MLLevelInfo, "unstable_folds", map[string]any{"min": lo, "max": hi})
	}

	if !model.DataFrom.IsZero() && !model.DataTo.IsZero() {
		days := model.DataTo.Sub(model.DataFrom).Hours() / 24
		if model.DataDays > 0 {
			// from -> to có thể chứa quãng không có dữ liệu (collector tắt): đếm ngày thực sự có dữ liệu
			days = float64(model.DataDays)
		}
		if need := rules.MinDataDays[asset]; days < need {
			add(MLLevelInfo, "little_data", map[string]any{"days": days, "need": need})
		}
	}
	if !model.TrainedAt.IsZero() && now.Sub(model.TrainedAt) > rules.StaleAfter {
		add(MLLevelWarning, "stale_model", map[string]any{"trainedAt": model.TrainedAt})
	}

	// Ngừng dự đoán: crypto lúc nào cũng phải có; chứng khoán chỉ xét trong giờ giao dịch
	if asset == domain.AssetTypeCrypto || marketOpen {
		if activity.LastCreatedAt == nil || now.Sub(*activity.LastCreatedAt) > rules.PredictionsStale {
			level := MLLevelWarning
			if asset == domain.AssetTypeCrypto {
				level = MLLevelCritical
			}
			params := map[string]any{}
			if activity.LastCreatedAt != nil {
				params["lastAt"] = *activity.LastCreatedAt
			}
			add(level, "no_recent_predictions", params)
		}
	}
	return out
}

// MLHealth: mức cao nhất trong các cảnh báo.
func MLHealth(warnings []MLWarning) string {
	health := MLLevelGood
	for _, w := range warnings {
		if mlLevelRank[w.Level] > mlLevelRank[health] {
			health = w.Level
		}
	}
	return health
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var vnZone = time.FixedZone("ICT", 7*60*60)

// vnMarketOpen: giờ khớp lệnh liên tục của sàn VN (thứ 2 - 6, 09:15 - 11:30, 13:00 - 14:30), chưa tính ngày lễ.
func vnMarketOpen(t time.Time) bool {
	local := t.In(vnZone)
	if wd := local.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	minute := local.Hour()*60 + local.Minute()
	return (minute >= 9*60+15 && minute < 11*60+30) || (minute >= 13*60 && minute < 14*60+30)
}

// MLAssetStatus: tình trạng mô hình 1 loại tài sản trên trang quản trị.
type MLAssetStatus struct {
	Asset    string
	Model    *domain.MLModelInfo
	Runs     []domain.ModelTrainingRun
	Activity domain.PredictionActivity
	Warnings []MLWarning
	Health   string
}

type MLStatus struct {
	ServiceError string // không gọi được ML service (rỗng = gọi được)
	Assets       []MLAssetStatus
}

const mlRunsPerAsset = 30

// MLMonitorUsecase: trang quản trị theo dõi mô hình AI - mô hình đang dùng, lịch sử train, cảnh báo.
type MLMonitorUsecase struct {
	source domain.MLModelSource
	repo   domain.MLMonitorRepository
	rules  MLRules
	now    func() time.Time
}

func NewMLMonitorUsecase(source domain.MLModelSource, repo domain.MLMonitorRepository) *MLMonitorUsecase {
	return &MLMonitorUsecase{source: source, repo: repo, rules: DefaultMLRules, now: time.Now}
}

func (uc *MLMonitorUsecase) Status(ctx context.Context) (*MLStatus, error) {
	now := uc.now()
	runs, err := uc.repo.RecentTrainingRuns(ctx, mlRunsPerAsset)
	if err != nil {
		return nil, apperror.Internal("Không đọc được lịch sử train", err)
	}
	activity, err := uc.repo.PredictionActivity(ctx, now.Add(-time.Hour))
	if err != nil {
		return nil, apperror.Internal("Không đọc được hoạt động dự đoán", err)
	}

	status := &MLStatus{}
	// ML service tắt vẫn hiện được lịch sử + hoạt động dự đoán, kèm lỗi
	models, err := uc.source.CurrentModels(ctx)
	if err != nil {
		status.ServiceError = err.Error()
	}

	runsByAsset := map[string][]domain.ModelTrainingRun{}
	for _, r := range runs {
		runsByAsset[r.Asset] = append(runsByAsset[r.Asset], r)
	}
	activityByAsset := map[string]domain.PredictionActivity{}
	for _, a := range activity {
		activityByAsset[a.AssetType] = a
	}

	for _, asset := range MLAssets {
		a := MLAssetStatus{Asset: asset, Model: models[asset], Runs: runsByAsset[asset], Activity: activityByAsset[asset]}
		a.Activity.AssetType = asset
		if status.ServiceError == "" {
			a.Warnings = EvaluateML(asset, a.Model, a.Runs, a.Activity, now, vnMarketOpen(now), uc.rules)
		}
		a.Health = MLHealth(a.Warnings)
		if status.ServiceError != "" {
			a.Health = MLLevelCritical
		}
		status.Assets = append(status.Assets, a)
	}
	return status, nil
}
