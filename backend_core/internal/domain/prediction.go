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
}

type PredictionRepository interface {
	// FindRecent: dự đoán có target_time >= since, cũ -> mới; nhiều mô hình cùng dự đoán 1 thời điểm thì lấy
	// bản ghi mới nhất (mô hình vừa train lại).
	FindRecent(ctx context.Context, symbolID string, since time.Time) ([]Prediction, error)
}
