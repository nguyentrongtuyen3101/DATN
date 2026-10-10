package analytics

import "math"

// Các hàm tính chỉ báo kỹ thuật thuần (không phụ thuộc DB) để dễ unit test.
// Quy ước chung: kết quả luôn dài bằng input, vị trí chưa đủ dữ liệu (giai đoạn warm-up) là NaN.

func nanSlice(n int) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = math.NaN()
	}
	return s
}

// SMA - trung bình cộng period giá trị gần nhất. Hợp lệ từ index period-1.
func SMA(values []float64, period int) []float64 {
	out := nanSlice(len(values))
	if period <= 0 || len(values) < period {
		return out
	}

	sum := 0.0
	for i, v := range values {
		sum += v
		if i >= period {
			sum -= values[i-period]
		}
		if i >= period-1 {
			out[i] = sum / float64(period)
		}
	}
	return out
}

// EMA - trung bình động lũy thừa, hệ số alpha = 2/(period+1).
// Giá trị đầu tiên (index period-1 tính từ phần tử hợp lệ đầu tiên) lấy bằng SMA của period phần tử đầu.
// NaN ở đầu input được bỏ qua, nên có thể tính EMA chồng lên kết quả của một chỉ báo khác (vd signal của MACD).
func EMA(values []float64, period int) []float64 {
	out := nanSlice(len(values))
	if period <= 0 {
		return out
	}

	start := 0
	for start < len(values) && math.IsNaN(values[start]) {
		start++
	}
	if len(values)-start < period {
		return out
	}

	sum := 0.0
	for i := start; i < start+period; i++ {
		sum += values[i]
	}
	seed := start + period - 1
	out[seed] = sum / float64(period)

	alpha := 2.0 / float64(period+1)
	for i := seed + 1; i < len(values); i++ {
		out[i] = alpha*values[i] + (1-alpha)*out[i-1]
	}
	return out
}

// RSI theo phương pháp làm mượt của Wilder (giống TradingView/StockCharts). Hợp lệ từ index period.
//   - Trung bình tăng/giảm đầu tiên = trung bình cộng của period lần thay đổi giá đầu tiên.
//   - Các bước sau: avg = (avg trước * (period-1) + thay đổi hiện tại) / period.
func RSI(closes []float64, period int) []float64 {
	out := nanSlice(len(closes))
	if period <= 0 || len(closes) <= period {
		return out
	}

	var avgGain, avgLoss float64
	for i := 1; i <= period; i++ {
		gain, loss := splitChange(closes[i] - closes[i-1])
		avgGain += gain
		avgLoss += loss
	}
	avgGain /= float64(period)
	avgLoss /= float64(period)
	out[period] = rsiValue(avgGain, avgLoss)

	for i := period + 1; i < len(closes); i++ {
		gain, loss := splitChange(closes[i] - closes[i-1])
		avgGain = (avgGain*float64(period-1) + gain) / float64(period)
		avgLoss = (avgLoss*float64(period-1) + loss) / float64(period)
		out[i] = rsiValue(avgGain, avgLoss)
	}
	return out
}

func splitChange(change float64) (gain, loss float64) {
	if change > 0 {
		return change, 0
	}
	return 0, -change
}

func rsiValue(avgGain, avgLoss float64) float64 {
	switch {
	case avgGain == 0 && avgLoss == 0:
		return 50 // giá đi ngang hoàn toàn: không thiên về bên nào
	case avgLoss == 0:
		return 100
	default:
		rs := avgGain / avgLoss
		return 100 - 100/(1+rs)
	}
}

// MACDResult: MACD = EMA(fast) - EMA(slow), Signal = EMA(signal) của MACD, Histogram = MACD - Signal.
type MACDResult struct {
	MACD      []float64
	Signal    []float64
	Histogram []float64
}

// MACD hợp lệ từ index slow-1, Signal/Histogram hợp lệ từ index slow+signal-2.
func MACD(closes []float64, fast, slow, signal int) MACDResult {
	fastEMA := EMA(closes, fast)
	slowEMA := EMA(closes, slow)

	macd := nanSlice(len(closes))
	for i := range closes {
		macd[i] = fastEMA[i] - slowEMA[i] // NaN nếu 1 trong 2 chưa hợp lệ
	}

	signalLine := EMA(macd, signal)
	histogram := nanSlice(len(closes))
	for i := range closes {
		histogram[i] = macd[i] - signalLine[i]
	}

	return MACDResult{MACD: macd, Signal: signalLine, Histogram: histogram}
}

// BollingerResult: Middle = SMA(period), Upper/Lower = Middle ± k * độ lệch chuẩn.
type BollingerResult struct {
	Upper  []float64
	Middle []float64
	Lower  []float64
}

// BollingerBands dùng độ lệch chuẩn tổng thể (chia cho period, không phải period-1)
// giống định nghĩa gốc của John Bollinger và TradingView. Hợp lệ từ index period-1.
func BollingerBands(closes []float64, period int, k float64) BollingerResult {
	middle := SMA(closes, period)
	upper := nanSlice(len(closes))
	lower := nanSlice(len(closes))

	for i := period - 1; i >= 0 && i < len(closes); i++ {
		mean := middle[i]
		variance := 0.0
		for _, v := range closes[i-period+1 : i+1] {
			variance += (v - mean) * (v - mean)
		}
		std := math.Sqrt(variance / float64(period))
		upper[i] = mean + k*std
		lower[i] = mean - k*std
	}

	return BollingerResult{Upper: upper, Middle: middle, Lower: lower}
}
