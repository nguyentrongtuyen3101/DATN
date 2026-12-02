package domain

import (
	"context"
	"time"
)

// Prediction là 1 dự đoán giá do ML service (Python) ghi vào bảng predictions; backend chỉ đọc.
type Prediction struct {
	ID             string
	SymbolID       string
	ModelName      string    // vd xgb-crypto-20261011T020000 (thuật toán - loại tài sản - phiên bản)
	TargetTime     time.Time // thời điểm giá được dự đoán
	PredictedPrice float64
	Confidence     *float64 // tỉ lệ đoán đúng chiều của mô hình khi kiểm tra walk-forward, nil = chưa có
	CreatedAt      time.Time
	// Giá lúc dự đoán + khoảng dự đoán 80% + yếu tố đóng góp nhiều nhất; nil với dự đoán của ML service bản cũ
	BasePrice   *float64
	LowerPrice  *float64
	UpperPrice  *float64
	Explanation []PredictionReason
}

// PredictionReason: 1 đặc trưng và mức nó đẩy dự đoán lên (Contribution > 0) / xuống, đơn vị log-return.
// Feature là tên đặc trưng của ML service (rsi_14, vol_z_48, time_of_day...), giao diện tự đổi thành câu chữ.
type PredictionReason struct {
	Feature      string  `json:"feature"`
	Value        float64 `json:"value"`
	Contribution float64 `json:"contribution"`
}

// PredictionAccuracy: kiểm chứng các dự đoán đã tới hạn của 1 mã so với giá thật tại thời điểm dự đoán.
type PredictionAccuracy struct {
	Evaluated      int      // số dự đoán đã tới hạn và có giá thật để so
	Moved          int      // trong đó số lần giá thật có thay đổi so với lúc dự đoán (đứng giá thì không tính đúng / sai chiều)
	DirectionHits  int      // số lần đoán đúng chiều tăng / giảm (trong Moved)
	MeanAbsErrPct  *float64 // sai số tuyệt đối trung bình của giá dự đoán so với giá thật (%)
	NaiveAbsErrPct *float64 // như trên nhưng đoán "giá không đổi" - mốc để so
	WithInterval   int      // số dự đoán có khoảng 80%
	InInterval     int      // số lần giá thật rơi vào khoảng đó
}

// PredictionSignal: dự đoán mới nhất còn hiệu lực của 1 mã, kèm giá hiện tại để tính mức thay đổi kỳ vọng.
type PredictionSignal struct {
	Symbol       Symbol
	Prediction   Prediction
	CurrentPrice float64
	RiskLevel    *string // mức rủi ro của mã (RiskLevel*), nil = chưa đủ dữ liệu
}

// ExpectedChangePercent: % chênh lệch giá dự đoán so với giá hiện tại (dương = kỳ vọng tăng).
func (s PredictionSignal) ExpectedChangePercent() float64 {
	if s.CurrentPrice == 0 {
		return 0
	}
	return (s.Prediction.PredictedPrice/s.CurrentPrice - 1) * 100
}

type PredictionRepository interface {
	// FindRecent: dự đoán có target_time >= since, cũ -> mới; nhiều mô hình cùng dự đoán 1 thời điểm thì lấy
	// bản ghi mới nhất (mô hình vừa train lại).
	FindRecent(ctx context.Context, symbolID string, since time.Time) ([]Prediction, error)
	// TopSignals: mỗi mã 1 dự đoán (bản ghi mới nhất) có target_time > now và được tạo sau createdSince,
	// sắp theo |mức thay đổi kỳ vọng so với giá hiện tại| giảm dần, tối đa limit mã.
	TopSignals(ctx context.Context, now, createdSince time.Time, limit int) ([]PredictionSignal, error)
	// Accuracy: kiểm chứng dự đoán có target_time trong (from, to] (mỗi thời điểm lấy bản ghi mới nhất).
	Accuracy(ctx context.Context, symbolID string, from, to time.Time) (*PredictionAccuracy, error)
}
