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
	BasePrice      *float64  `json:"basePrice"`  // giá lúc dự đoán
	LowerPrice     *float64  `json:"lowerPrice"` // khoảng dự đoán 80%, null = mô hình bản cũ
	UpperPrice     *float64  `json:"upperPrice"`
	// Yếu tố đóng góp nhiều nhất (contribution > 0 = đẩy dự đoán tăng), luôn là mảng
	Explanation []domain.PredictionReason `json:"explanation"`
}

type PredictionListResponse struct {
	Ticker      string               `json:"ticker"`
	Predictions []PredictionResponse `json:"predictions"`
}

func toPredictionResponse(p domain.Prediction) PredictionResponse {
	explanation := p.Explanation
	if explanation == nil {
		explanation = []domain.PredictionReason{}
	}
	return PredictionResponse{
		ModelName: p.ModelName, TargetTime: p.TargetTime, PredictedPrice: p.PredictedPrice,
		Confidence: p.Confidence, CreatedAt: p.CreatedAt,
		BasePrice: p.BasePrice, LowerPrice: p.LowerPrice, UpperPrice: p.UpperPrice, Explanation: explanation,
	}
}

type PredictionSignalResponse struct {
	Symbol                SymbolResponse     `json:"symbol"`
	Prediction            PredictionResponse `json:"prediction"`
	CurrentPrice          float64            `json:"currentPrice"`
	ExpectedChangePercent float64            `json:"expectedChangePercent"` // % giá dự đoán so với giá hiện tại
	RiskLevel             *string            `json:"riskLevel"`             // low / medium / high, null = chưa đủ dữ liệu
}

func toPredictionSignalResponse(s domain.PredictionSignal) PredictionSignalResponse {
	return PredictionSignalResponse{
		Symbol:                toSymbolResponse(s.Symbol),
		Prediction:            toPredictionResponse(s.Prediction),
		CurrentPrice:          s.CurrentPrice,
		ExpectedChangePercent: s.ExpectedChangePercent(),
		RiskLevel:             s.RiskLevel,
	}
}

type PredictionAccuracyResponse struct {
	Ticker            string   `json:"ticker"`
	Days              int      `json:"days"`
	Evaluated         int      `json:"evaluated"`         // số dự đoán đã tới hạn được kiểm chứng
	DirectionAccuracy *float64 `json:"directionAccuracy"` // tỉ lệ đúng chiều (0-1), null = chưa có lần nào giá thay đổi
	DirectionSamples  int      `json:"directionSamples"`
	MeanAbsErrorPct   *float64 `json:"meanAbsErrorPct"`  // sai số TB của giá dự đoán (%)
	NaiveAbsErrorPct  *float64 `json:"naiveAbsErrorPct"` // sai số TB nếu đoán "giá không đổi" (%)
	IntervalCoverage  *float64 `json:"intervalCoverage"` // tỉ lệ giá thật nằm trong khoảng 80% (0-1)
	IntervalSamples   int      `json:"intervalSamples"`
}

func toPredictionAccuracyResponse(ticker string, days int, a *domain.PredictionAccuracy) PredictionAccuracyResponse {
	ratio := func(n, d int) *float64 {
		if d == 0 {
			return nil
		}
		v := float64(n) / float64(d)
		return &v
	}
	return PredictionAccuracyResponse{
		Ticker: ticker, Days: days, Evaluated: a.Evaluated,
		DirectionAccuracy: ratio(a.DirectionHits, a.Moved), DirectionSamples: a.Moved,
		MeanAbsErrorPct: a.MeanAbsErrPct, NaiveAbsErrorPct: a.NaiveAbsErrPct,
		IntervalCoverage: ratio(a.InInterval, a.WithInterval), IntervalSamples: a.WithInterval,
	}
}

type AnomalyResponse struct {
	Symbol      SymbolResponse `json:"symbol"`
	OpenTime    time.Time      `json:"openTime"` // nến 5 phút bất thường
	Close       float64        `json:"close"`
	Kinds       []string       `json:"kinds"`       // volume_spike / price_move
	VolumeRatio *float64       `json:"volumeRatio"` // khối lượng / trung bình ~4 giờ trước
	ReturnPct   *float64       `json:"returnPct"`   // % thay đổi so với nến trước
	ZScore      *float64       `json:"zScore"`
	Severity    float64        `json:"severity"`
}

func toAnomalyResponse(a domain.Anomaly) AnomalyResponse {
	return AnomalyResponse{
		Symbol: toSymbolResponse(a.Symbol), OpenTime: a.OpenTime, Close: a.Close, Kinds: a.Kinds,
		VolumeRatio: a.VolumeRatio, ReturnPct: a.ReturnPct, ZScore: a.ZScore, Severity: a.Severity,
	}
}

type RiskProfileResponse struct {
	Ticker      string    `json:"ticker"`
	Benchmark   string    `json:"benchmark"`
	Volatility  *float64  `json:"volatility"`  // độ biến động năm hoá (0.35 = 35%)
	MaxDrawdown *float64  `json:"maxDrawdown"` // sụt giảm lớn nhất từ đỉnh trong 30 ngày (-0.12 = -12%)
	Beta        *float64  `json:"beta"`
	Correlation *float64  `json:"correlation"`
	Level       *string   `json:"level"` // low / medium / high, null = chưa đủ dữ liệu
	Samples     int       `json:"samples"`
	ComputedAt  time.Time `json:"computedAt"`
}

func toRiskProfileResponse(p *domain.RiskProfile) RiskProfileResponse {
	return RiskProfileResponse{
		Ticker: p.Symbol.Ticker, Benchmark: p.Benchmark, Volatility: p.Volatility, MaxDrawdown: p.MaxDrawdown,
		Beta: p.Beta, Correlation: p.Correlation, Level: p.Level, Samples: p.Samples, ComputedAt: p.ComputedAt,
	}
}
