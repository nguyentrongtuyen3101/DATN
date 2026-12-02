package domain

import (
	"context"
	"time"
)

// Mức rủi ro của 1 mã theo độ biến động năm hoá (xem usecase/analysis).
const (
	RiskLevelLow    = "low"
	RiskLevelMedium = "medium"
	RiskLevelHigh   = "high"
)

// AnomalyStat: nến 5 phút đã đóng mới nhất của 1 mã so với ~48 nến trước nó - đầu vào để phát hiện bất thường.
type AnomalyStat struct {
	Symbol       Symbol
	OpenTime     time.Time
	Close        float64
	Volume       float64
	Return       *float64 // log-return so với nến trước, nil = không có nến trước
	AvgPrevVol   *float64 // khối lượng trung bình các nến trước
	StdPrevRet   *float64 // độ lệch chuẩn return các nến trước
	PrevBarCount int      // số nến trước dùng để so
}

// Anomaly: 1 biến động bất thường đã được phát hiện.
type Anomaly struct {
	Symbol      Symbol
	OpenTime    time.Time
	Close       float64
	Kinds       []string // AnomalyVolumeSpike / AnomalyPriceMove (có thể cả 2)
	VolumeRatio *float64 // khối lượng nến / trung bình các nến trước
	ReturnPct   *float64 // % thay đổi giá so với nến trước
	ZScore      *float64 // return so với độ lệch chuẩn thường ngày của chính mã đó
	Severity    float64  // mức nổi bật để sắp xếp (>= 1)
}

const (
	AnomalyVolumeSpike = "volume_spike"
	AnomalyPriceMove   = "price_move"
)

// RiskProfile: chỉ số rủi ro của 1 mã tính từ nến 1 giờ trong 30 ngày gần nhất.
type RiskProfile struct {
	Symbol      Symbol
	Benchmark   string   // mã tham chiếu: VNINDEX (cổ phiếu, chỉ số) / BTCUSDT (crypto)
	Volatility  *float64 // độ lệch chuẩn return năm hoá (0.35 = 35%/năm)
	MaxDrawdown *float64 // mức sụt giảm lớn nhất từ đỉnh (-0.12 = -12%)
	Beta        *float64 // độ nhạy so với mã tham chiếu
	Correlation *float64 // tương quan với mã tham chiếu (-1..1)
	Level       *string  // RiskLevel*, nil = chưa đủ dữ liệu
	Samples     int      // số return 1 giờ đã dùng
	ComputedAt  time.Time
}

type AnalysisRepository interface {
	// RecentAnomalyStats: mọi mã đang theo dõi có nến 5 phút đã đóng (open_time <= closedBefore) mới hơn freshAfter.
	RecentAnomalyStats(ctx context.Context, closedBefore, freshAfter time.Time) ([]AnomalyStat, error)
	// RefreshRiskProfiles tính lại bảng symbol_risk từ nến 1 giờ sau since; trả về số mã đã cập nhật.
	RefreshRiskProfiles(ctx context.Context, since time.Time) (int64, error)
	// FindRiskProfile: ErrNotFound nếu mã chưa được tính.
	FindRiskProfile(ctx context.Context, symbolID string) (*RiskProfile, error)
}
