package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// MLServiceClient đọc thông tin mô hình từ ML service (Python) cho trang quản trị.
type MLServiceClient struct {
	baseURL string
	client  *http.Client
}

func NewMLServiceClient(baseURL string) *MLServiceClient {
	return &MLServiceClient{baseURL: strings.TrimSuffix(baseURL, "/"), client: &http.Client{Timeout: 5 * time.Second}}
}

// Khớp GET /models của ml_service (app/main.py). Số dạng con trỏ: NaN được Python trả về null.
type mlModelJSON struct {
	ModelName string `json:"model_name"`
	TrainedAt string `json:"trained_at"`
	Horizon   int    `json:"horizon"`
	Timeframe string `json:"timeframe"`
	Data      struct {
		Rows    int    `json:"rows"`
		Symbols int    `json:"symbols"`
		From    string `json:"from"`
		To      string `json:"to"`
		Days    int    `json:"days"`
	} `json:"data"`
	Metrics struct {
		N             int      `json:"n"`
		DirAcc        *float64 `json:"dir_acc"`
		DirBaseline   *float64 `json:"dir_baseline"`
		Skill         *float64 `json:"skill"`
		Coverage      *float64 `json:"coverage"`
		IntervalWidth *float64 `json:"interval_width"`
		Corr          *float64 `json:"corr"`
	} `json:"metrics"`
	Folds []struct {
		Fold        int      `json:"fold"`
		DirAcc      *float64 `json:"dir_acc"`
		DirBaseline *float64 `json:"dir_baseline"`
		Skill       *float64 `json:"skill"`
		Coverage    *float64 `json:"coverage"`
		N           int      `json:"n"`
	} `json:"folds"`
	FeatureImportance map[string]float64 `json:"feature_importance"`
}

func (c *MLServiceClient) CurrentModels(ctx context.Context) (map[string]*domain.MLModelInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không gọi được ML service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ML service trả HTTP %d", resp.StatusCode)
	}

	var raw map[string]*mlModelJSON
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("đọc /models của ML service lỗi: %w", err)
	}
	out := make(map[string]*domain.MLModelInfo, len(raw))
	for asset, m := range raw {
		if m == nil {
			out[asset] = nil
			continue
		}
		info := &domain.MLModelInfo{
			ModelName: m.ModelName, Horizon: m.Horizon, Timeframe: m.Timeframe,
			Rows: m.Data.Rows, Symbols: m.Data.Symbols, DataDays: m.Data.Days,
			TrainedAt: parseMLTime(m.TrainedAt), DataFrom: parseMLTime(m.Data.From), DataTo: parseMLTime(m.Data.To),
			Metrics: domain.MLMetrics{
				DirAcc: m.Metrics.DirAcc, DirBaseline: m.Metrics.DirBaseline, Skill: m.Metrics.Skill, Coverage: m.Metrics.Coverage,
				IntervalWidth: m.Metrics.IntervalWidth, Corr: m.Metrics.Corr, TestSamples: m.Metrics.N,
			},
			FeatureImportance: m.FeatureImportance,
		}
		for _, f := range m.Folds {
			info.Folds = append(info.Folds, domain.MLFold{Fold: f.Fold, DirAcc: f.DirAcc, DirBaseline: f.DirBaseline, Skill: f.Skill, Coverage: f.Coverage, Samples: f.N})
		}
		out[asset] = info
	}
	return out, nil
}

// parseMLTime: Python ghi "2026-12-01T16:00:50+00:00" (isoformat) hoặc "2026-10-11 07:10:00+00:00" (str của pandas).
func parseMLTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05.999999Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
