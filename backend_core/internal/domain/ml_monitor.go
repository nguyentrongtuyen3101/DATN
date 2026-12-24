package domain

import (
	"context"
	"time"
)

// MLModelInfo: mô hình đang dùng của 1 loại tài sản, đọc từ ML service (GET /models).
type MLModelInfo struct {
	ModelName         string
	TrainedAt         time.Time
	Horizon           int    // số nến dự đoán tới
	Timeframe         string // khung nến, vd 5m
	Rows              int    // số mẫu train
	Symbols           int
	DataFrom, DataTo  time.Time
	DataDays          int // số ngày THỰC SỰ có dữ liệu trong [DataFrom, DataTo] (0 = mô hình cũ chưa ghi)
	Metrics           MLMetrics
	Folds             []MLFold
	FeatureImportance map[string]float64
}

// MLMetrics: kết quả kiểm tra walk-forward (nil = không có / không tính được).
type MLMetrics struct {
	DirAcc        *float64 // tỉ lệ đoán đúng chiều (0.5 = đoán bừa)
	DirBaseline   *float64 // đúng chiều của cách đoán "luôn theo chiều chiếm đa số lúc train" (không nhìn trước đoạn kiểm tra) - DirAcc phải vượt mức này
	Skill         *float64 // 1 - MAE / MAE của "giá không đổi" (> 0 là tốt hơn)
	Coverage      *float64 // tỉ lệ giá thật nằm trong khoảng 80% (mong muốn ~0.8), nil = mô hình chưa có khoảng
	IntervalWidth *float64
	Corr          *float64
	TestSamples   int
}

type MLFold struct {
	Fold        int
	DirAcc      *float64
	DirBaseline *float64
	Skill       *float64
	Coverage    *float64
	Samples     int
}

// Kết quả 1 lần train (bảng model_training_runs do ML service ghi).
const (
	TrainStatusPromoted      = "promoted"        // train xong, đang dùng mô hình mới
	TrainStatusKeptOld       = "kept_old"        // train xong nhưng kém hơn -> giữ mô hình cũ
	TrainStatusNotEnoughData = "not_enough_data" // không đủ dữ liệu để train
	TrainStatusFailed        = "failed"          // lỗi
)

type ModelTrainingRun struct {
	ID         int64
	Asset      string
	Status     string
	ModelName  *string
	StartedAt  time.Time
	FinishedAt time.Time
	DirAcc     *float64
	Skill      *float64
	Coverage   *float64
	Rows       *int
	Symbols    *int
	Message    *string
}

// PredictionActivity: ML service còn đang dự đoán không (theo loại tài sản).
type PredictionActivity struct {
	AssetType     string
	LastCreatedAt *time.Time
	LastHour      int
}

// MLModelSource đọc mô hình đang dùng từ ML service; map theo loại tài sản, giá trị nil = chưa có mô hình.
type MLModelSource interface {
	CurrentModels(ctx context.Context) (map[string]*MLModelInfo, error)
}

type MLMonitorRepository interface {
	// RecentTrainingRuns: perAsset lần train gần nhất của mỗi loại tài sản, mới -> cũ.
	RecentTrainingRuns(ctx context.Context, perAsset int) ([]ModelTrainingRun, error)
	// PredictionActivity: dự đoán gần nhất + số dự đoán tạo sau since, theo loại tài sản.
	PredictionActivity(ctx context.Context, since time.Time) ([]PredictionActivity, error)
}
