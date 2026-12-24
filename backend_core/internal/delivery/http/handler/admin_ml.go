package handler

import (
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/admin"
)

const mlTopFeatures = 8

type MLStatusResponse struct {
	ServiceError string            `json:"serviceError,omitempty"` // không gọi được ML service
	Assets       []MLAssetResponse `json:"assets"`
}

type MLAssetResponse struct {
	Asset    string              `json:"asset"`
	Health   string              `json:"health"` // good / info / warning / critical
	Model    *MLModelResponse    `json:"model"`  // null = chưa có mô hình / không gọi được ML service
	Runs     []MLRunResponse     `json:"runs"`   // lịch sử train, mới -> cũ
	Activity MLActivityResponse  `json:"activity"`
	Warnings []MLWarningResponse `json:"warnings"`
}

type MLModelResponse struct {
	ModelName     string              `json:"modelName"`
	TrainedAt     time.Time           `json:"trainedAt"`
	Horizon       int                 `json:"horizon"`
	Timeframe     string              `json:"timeframe"`
	Rows          int                 `json:"rows"`
	Symbols       int                 `json:"symbols"`
	DataFrom      time.Time           `json:"dataFrom"`
	DataTo        time.Time           `json:"dataTo"`
	DataDays      int                 `json:"dataDays"` // 0 = mô hình cũ chưa ghi
	DirAcc        *float64            `json:"dirAcc"`
	DirBaseline   *float64            `json:"dirBaseline"`
	Skill         *float64            `json:"skill"`
	Coverage      *float64            `json:"coverage"`
	IntervalWidth *float64            `json:"intervalWidth"`
	Corr          *float64            `json:"corr"`
	TestSamples   int                 `json:"testSamples"`
	Folds         []MLFoldResponse    `json:"folds"`
	TopFeatures   []MLFeatureResponse `json:"topFeatures"`
}

type MLFoldResponse struct {
	Fold        int      `json:"fold"`
	DirAcc      *float64 `json:"dirAcc"`
	DirBaseline *float64 `json:"dirBaseline"`
	Skill       *float64 `json:"skill"`
	Coverage    *float64 `json:"coverage"`
	Samples     int      `json:"samples"`
}

type MLFeatureResponse struct {
	Name       string  `json:"name"`
	Importance float64 `json:"importance"` // tỉ lệ trong tổng độ quan trọng (0-1)
}

type MLRunResponse struct {
	ID         int64     `json:"id"`
	Status     string    `json:"status"` // promoted / kept_old / not_enough_data / failed
	ModelName  *string   `json:"modelName"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	DirAcc     *float64  `json:"dirAcc"`
	Skill      *float64  `json:"skill"`
	Coverage   *float64  `json:"coverage"`
	Rows       *int      `json:"rows"`
	Symbols    *int      `json:"symbols"`
	Message    *string   `json:"message"`
}

type MLActivityResponse struct {
	LastPredictionAt *time.Time `json:"lastPredictionAt"`
	LastHour         int        `json:"lastHour"` // số dự đoán trong 1 giờ qua
}

type MLWarningResponse struct {
	Level  string         `json:"level"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

func toMLModelResponse(m *domain.MLModelInfo) *MLModelResponse {
	if m == nil {
		return nil
	}
	out := &MLModelResponse{
		ModelName: m.ModelName, TrainedAt: m.TrainedAt, Horizon: m.Horizon, Timeframe: m.Timeframe,
		Rows: m.Rows, Symbols: m.Symbols, DataFrom: m.DataFrom, DataTo: m.DataTo, DataDays: m.DataDays,
		DirAcc: m.Metrics.DirAcc, DirBaseline: m.Metrics.DirBaseline, Skill: m.Metrics.Skill, Coverage: m.Metrics.Coverage,
		IntervalWidth: m.Metrics.IntervalWidth, Corr: m.Metrics.Corr, TestSamples: m.Metrics.TestSamples,
		Folds: []MLFoldResponse{}, TopFeatures: []MLFeatureResponse{},
	}
	for _, f := range m.Folds {
		out.Folds = append(out.Folds, MLFoldResponse{Fold: f.Fold, DirAcc: f.DirAcc, DirBaseline: f.DirBaseline, Skill: f.Skill, Coverage: f.Coverage, Samples: f.Samples})
	}
	var total float64
	for name, v := range m.FeatureImportance {
		total += v
		out.TopFeatures = append(out.TopFeatures, MLFeatureResponse{Name: name, Importance: v})
	}
	sort.Slice(out.TopFeatures, func(i, j int) bool { return out.TopFeatures[i].Importance > out.TopFeatures[j].Importance })
	out.TopFeatures = out.TopFeatures[:min(mlTopFeatures, len(out.TopFeatures))]
	if total > 0 {
		for i := range out.TopFeatures {
			out.TopFeatures[i].Importance /= total
		}
	}
	return out
}

func toMLStatusResponse(s *admin.MLStatus) MLStatusResponse {
	out := MLStatusResponse{ServiceError: s.ServiceError, Assets: []MLAssetResponse{}}
	for _, a := range s.Assets {
		item := MLAssetResponse{
			Asset: a.Asset, Health: a.Health, Model: toMLModelResponse(a.Model),
			Runs: []MLRunResponse{}, Warnings: []MLWarningResponse{},
			Activity: MLActivityResponse{LastPredictionAt: a.Activity.LastCreatedAt, LastHour: a.Activity.LastHour},
		}
		for _, r := range a.Runs {
			item.Runs = append(item.Runs, MLRunResponse{
				ID: r.ID, Status: r.Status, ModelName: r.ModelName, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
				DirAcc: r.DirAcc, Skill: r.Skill, Coverage: r.Coverage, Rows: r.Rows, Symbols: r.Symbols, Message: r.Message,
			})
		}
		for _, w := range a.Warnings {
			params := w.Params
			if params == nil {
				params = map[string]any{}
			}
			item.Warnings = append(item.Warnings, MLWarningResponse{Level: w.Level, Code: w.Code, Params: params})
		}
		out.Assets = append(out.Assets, item)
	}
	return out
}

// MLStatus - GET /api/v1/admin/ml: mô hình AI đang dùng, lịch sử train, cảnh báo.
func (h *AdminHandler) MLStatus(c *gin.Context) {
	status, err := h.ml.Status(c.Request.Context())
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toMLStatusResponse(status))
}
