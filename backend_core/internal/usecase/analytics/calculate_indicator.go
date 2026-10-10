package analytics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	IndicatorRSI       = "rsi"
	IndicatorMACD      = "macd"
	IndicatorBollinger = "bb"

	DefaultIndicatorLimit = 200
	MaxIndicatorLimit     = 1000

	// indicatorWarmup: số nến lấy thêm trước khoảng cần trả về. RSI/MACD dùng làm mượt lũy thừa
	// nên phụ thuộc toàn bộ lịch sử - lấy dư nến cho giá trị hội tụ, gần với số liệu trên TradingView.
	indicatorWarmup = 150
)

// Tham số mặc định phổ biến của từng chỉ báo.
const (
	rsiPeriod       = 14
	macdFast        = 12
	macdSlow        = 26
	macdSignal      = 9
	bollingerPeriod = 20
	bollingerK      = 2.0
)

// CalculateIndicatorInput là input sạch cho usecase - tầng HTTP tự map query param sang đây.
type CalculateIndicatorInput struct {
	Ticker    string
	Timeframe string // 1m, 5m, 1h, 1d
	Type      string // rsi, macd, bb
	Limit     int    // số điểm trả về, 0 = mặc định
}

// IndicatorPoint là giá trị chỉ báo tại 1 nến. Values nil ở giai đoạn warm-up (chưa đủ dữ liệu).
//   - rsi:  {"rsi"}
//   - macd: {"macd", "signal", "histogram"}
//   - bb:   {"upper", "middle", "lower"}
type IndicatorPoint struct {
	Time   time.Time
	Values map[string]*float64
}

// CalculateIndicatorUsecase tính chỉ báo khi có request, dựa trên nến đã gộp (không lưu bảng riêng).
type CalculateIndicatorUsecase struct {
	symbolRepo domain.SymbolRepository
	candleRepo domain.CandleRepository
}

func NewCalculateIndicatorUsecase(symbolRepo domain.SymbolRepository, candleRepo domain.CandleRepository) *CalculateIndicatorUsecase {
	return &CalculateIndicatorUsecase{symbolRepo: symbolRepo, candleRepo: candleRepo}
}

func (uc *CalculateIndicatorUsecase) Handle(ctx context.Context, input CalculateIndicatorInput) ([]IndicatorPoint, error) {
	tf, ok := domain.ParseTimeframe(input.Timeframe)
	if !ok {
		return nil, apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
			{Field: "timeframe", Message: "Chỉ hỗ trợ 1m, 5m, 1h, 1d"},
		})
	}

	compute, ok := indicatorFuncs[input.Type]
	if !ok {
		return nil, apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
			{Field: "type", Message: "Chỉ hỗ trợ rsi, macd, bb"},
		})
	}

	limit := input.Limit
	if limit <= 0 {
		limit = DefaultIndicatorLimit
	}
	if limit > MaxIndicatorLimit {
		limit = MaxIndicatorLimit
	}

	symbol, err := uc.symbolRepo.FindByTicker(ctx, input.Ticker)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound(fmt.Sprintf("Symbol %s không tồn tại", input.Ticker), err)
	}
	if err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không đọc được symbol %s", input.Ticker), err)
	}

	candles, err := uc.candleRepo.FindLatest(ctx, symbol.ID, tf.Name, limit+indicatorWarmup)
	if err != nil {
		return nil, apperror.Internal("Không lấy được dữ liệu nến", err)
	}

	closes := make([]float64, len(candles))
	for i, c := range candles {
		closes[i] = c.ClosePrice
	}
	series := compute(closes)

	// Bỏ phần warm-up, chỉ trả về limit điểm cuối
	start := 0
	if len(candles) > limit {
		start = len(candles) - limit
	}

	points := make([]IndicatorPoint, 0, len(candles)-start)
	for i := start; i < len(candles); i++ {
		values := make(map[string]*float64, len(series))
		for name, s := range series {
			values[name] = finiteOrNil(s[i])
		}
		points = append(points, IndicatorPoint{Time: candles[i].OpenTime, Values: values})
	}
	return points, nil
}

// indicatorFuncs: mỗi loại chỉ báo trả về các đường kết quả theo tên, cùng độ dài với closes.
var indicatorFuncs = map[string]func(closes []float64) map[string][]float64{
	IndicatorRSI: func(closes []float64) map[string][]float64 {
		return map[string][]float64{"rsi": RSI(closes, rsiPeriod)}
	},
	IndicatorMACD: func(closes []float64) map[string][]float64 {
		m := MACD(closes, macdFast, macdSlow, macdSignal)
		return map[string][]float64{"macd": m.MACD, "signal": m.Signal, "histogram": m.Histogram}
	},
	IndicatorBollinger: func(closes []float64) map[string][]float64 {
		b := BollingerBands(closes, bollingerPeriod, bollingerK)
		return map[string][]float64{"upper": b.Upper, "middle": b.Middle, "lower": b.Lower}
	},
}

// finiteOrNil đổi NaN/Inf thành nil vì encoding/json không mã hoá được NaN.
func finiteOrNil(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}
