package handler

import (
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/analytics"
)

// DTO trả về cho client - domain không có json tag nên map sang đây.

type SymbolResponse struct {
	Ticker    string `json:"ticker"`
	Name      string `json:"name"`
	AssetType string `json:"assetType"`
	Exchange  string `json:"exchange"`
	Tracked   bool   `json:"tracked"` // có dữ liệu giá cập nhật định kỳ
	Rank      *int32 `json:"rank"`    // hạng khối lượng 24h trong loại tài sản (1 = lớn nhất), null = không có
}

type LatestPriceResponse struct {
	Ticker     string    `json:"ticker"`
	Price      float64   `json:"price"`
	Open       *float64  `json:"open"` // null với index
	High       *float64  `json:"high"`
	Low        *float64  `json:"low"`
	Volume     float64   `json:"volume"`
	Source     string    `json:"source"`
	RecordedAt time.Time `json:"recordedAt"`
}

type CandleResponse struct {
	Time   time.Time `json:"time"` // thời điểm mở nến
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
}

type CandleListResponse struct {
	Ticker    string           `json:"ticker"`
	Timeframe string           `json:"timeframe"`
	Candles   []CandleResponse `json:"candles"`
}

type IndicatorPointResponse struct {
	Time   time.Time           `json:"time"`
	Values map[string]*float64 `json:"values"` // null ở giai đoạn warm-up
}

type IndicatorResponse struct {
	Ticker    string                   `json:"ticker"`
	Timeframe string                   `json:"timeframe"`
	Type      string                   `json:"type"`
	Points    []IndicatorPointResponse `json:"points"`
}

func toSymbolResponse(s domain.Symbol) SymbolResponse {
	return SymbolResponse{
		Ticker: s.Ticker, Name: s.Name, AssetType: s.AssetType, Exchange: s.Exchange, Tracked: s.IsTracked,
		Rank: s.VolumeRank,
	}
}

func toCandleResponse(c domain.Candle) CandleResponse {
	return CandleResponse{
		Time: c.OpenTime, Open: c.OpenPrice, High: c.HighPrice, Low: c.LowPrice, Close: c.ClosePrice, Volume: c.Volume,
	}
}

func toIndicatorPointResponse(p analytics.IndicatorPoint) IndicatorPointResponse {
	return IndicatorPointResponse{Time: p.Time, Values: p.Values}
}

type PredictionResponse struct {
	ModelName      string    `json:"modelName"`
	TargetTime     time.Time `json:"targetTime"`
	PredictedPrice float64   `json:"predictedPrice"`
	Confidence     *float64  `json:"confidence"` // tỉ lệ đoán đúng chiều khi kiểm tra walk-forward (0-1), null = chưa có
	CreatedAt      time.Time `json:"createdAt"`
}

type PredictionListResponse struct {
	Ticker      string               `json:"ticker"`
	Predictions []PredictionResponse `json:"predictions"`
}

func toPredictionResponse(p domain.Prediction) PredictionResponse {
	return PredictionResponse{
		ModelName: p.ModelName, TargetTime: p.TargetTime, PredictedPrice: p.PredictedPrice,
		Confidence: p.Confidence, CreatedAt: p.CreatedAt,
	}
}
