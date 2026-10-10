package analytics

import (
	"math"
	"testing"
)

const eps = 1e-9

func assertClose(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.IsNaN(want) {
		if !math.IsNaN(got) {
			t.Errorf("%s = %v, muốn NaN", name, got)
		}
		return
	}
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Errorf("%s = %v, muốn %v (sai số cho phép %v)", name, got, want, tol)
	}
}

func assertSeries(t *testing.T, name string, got, want []float64, tol float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: độ dài %d, muốn %d", name, len(got), len(want))
	}
	for i := range want {
		assertClose(t, name, got[i], want[i], tol)
	}
}

func linear(n int) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = float64(i)
	}
	return s
}

func constant(n int, v float64) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = v
	}
	return s
}

var nan = math.NaN()

func TestSMA(t *testing.T) {
	got := SMA([]float64{1, 2, 3, 4, 5}, 3)
	assertSeries(t, "SMA", got, []float64{nan, nan, 2, 3, 4}, eps)
}

func TestSMA_NotEnoughData(t *testing.T) {
	assertSeries(t, "SMA", SMA([]float64{1, 2}, 3), []float64{nan, nan}, eps)
}

func TestEMA(t *testing.T) {
	// period 3 -> alpha 0.5, seed = SMA(1,2,3) = 2
	// idx3: 0.5*4 + 0.5*2 = 3, idx4: 0.5*5 + 0.5*3 = 4
	got := EMA([]float64{1, 2, 3, 4, 5}, 3)
	assertSeries(t, "EMA", got, []float64{nan, nan, 2, 3, 4}, eps)
}

func TestEMA_SkipsLeadingNaN(t *testing.T) {
	got := EMA([]float64{nan, nan, 1, 2, 3, 4}, 3)
	assertSeries(t, "EMA", got, []float64{nan, nan, nan, nan, 2, 3}, eps)
}

// Bộ dữ liệu ví dụ RSI(14) trong bảng tính của StockCharts (ChartSchool - "Relative Strength Index"),
// được dùng rộng rãi để đối chiếu cách làm mượt Wilder. Giá gốc 4 chữ số thập phân
// (bản làm tròn 2 chữ số hiển thị trên web cho kết quả lệch ~0.07), kết quả công bố làm tròn 2 chữ số.
func TestRSI_StockChartsExample(t *testing.T) {
	closes := []float64{
		44.3389, 44.0902, 44.1497, 43.6124, 44.3278, 44.8264, 45.0955, 45.4245, 45.8433, 46.0826,
		45.8931, 46.0328, 45.6140, 46.2820, 46.2820, 46.0028, 46.0328, 46.4116, 46.2222, 45.6439,
		46.2122, 46.2521, 45.7137, 46.4515, 45.7835, 45.3548, 44.0288, 44.1783, 44.2181, 44.5672,
		43.4205, 42.6628, 43.1314,
	}
	want := []float64{
		70.53, 66.32, 66.55, 69.41, 66.36, 57.97, 62.93, 63.26, 56.06, 62.38,
		54.71, 50.42, 39.99, 41.46, 41.87, 45.46, 37.30, 33.08, 37.77,
	}

	got := RSI(closes, 14)
	for i := 0; i < 14; i++ {
		assertClose(t, "RSI warm-up", got[i], nan, 0)
	}
	for i, w := range want {
		assertClose(t, "RSI", got[14+i], w, 0.01)
	}
}

func TestRSI_EdgeCases(t *testing.T) {
	up := RSI(linear(20), 14)
	assertClose(t, "RSI chỉ tăng", up[19], 100, eps)

	down := linear(20)
	for i := range down {
		down[i] = -down[i]
	}
	assertClose(t, "RSI chỉ giảm", RSI(down, 14)[19], 0, eps)

	assertClose(t, "RSI đi ngang", RSI(constant(20, 10), 14)[19], 50, eps)

	for _, v := range RSI(linear(14), 14) {
		assertClose(t, "RSI thiếu dữ liệu", v, nan, 0)
	}
}

// Với chuỗi tuyến tính x_i = i, EMA(n) khởi tạo bằng SMA luôn trễ đúng (n-1)/2 so với giá
// (SMA của đoạn tuyến tính trễ (n-1)/2, và công thức EMA giữ nguyên độ trễ đó).
// => MACD(12, 26) = 12.5 - 5.5 = 7 ở mọi điểm hợp lệ, Signal = 7, Histogram = 0.
func TestMACD_LinearSeries(t *testing.T) {
	m := MACD(linear(60), 12, 26, 9)

	for i := 0; i < 25; i++ {
		assertClose(t, "MACD warm-up", m.MACD[i], nan, 0)
	}
	for i := 25; i < 60; i++ {
		assertClose(t, "MACD", m.MACD[i], 7, 1e-9)
	}

	// Signal cần 9 điểm MACD hợp lệ: hợp lệ từ index 25 + 9 - 1 = 33
	for i := 0; i < 33; i++ {
		assertClose(t, "Signal warm-up", m.Signal[i], nan, 0)
		assertClose(t, "Histogram warm-up", m.Histogram[i], nan, 0)
	}
	for i := 33; i < 60; i++ {
		assertClose(t, "Signal", m.Signal[i], 7, 1e-9)
		assertClose(t, "Histogram", m.Histogram[i], 0, 1e-9)
	}
}

func TestMACD_Constant(t *testing.T) {
	m := MACD(constant(40, 100), 12, 26, 9)
	assertClose(t, "MACD", m.MACD[39], 0, eps)
	assertClose(t, "Signal", m.Signal[39], 0, eps)
	assertClose(t, "Histogram", m.Histogram[39], 0, eps)
}

func TestBollingerBands(t *testing.T) {
	// [1..5]: mean 3, phương sai tổng thể (4+1+0+1+4)/5 = 2, std = √2
	b := BollingerBands([]float64{1, 2, 3, 4, 5}, 5, 2)
	sqrt2 := math.Sqrt(2)

	assertSeries(t, "Middle", b.Middle, []float64{nan, nan, nan, nan, 3}, eps)
	assertSeries(t, "Upper", b.Upper, []float64{nan, nan, nan, nan, 3 + 2*sqrt2}, eps)
	assertSeries(t, "Lower", b.Lower, []float64{nan, nan, nan, nan, 3 - 2*sqrt2}, eps)
}

func TestBollingerBands_RollingWindow(t *testing.T) {
	// cửa sổ [2,4,4,4,5,5,7,9] - ví dụ kinh điển của độ lệch chuẩn tổng thể: mean 5, std 2
	closes := []float64{100, 2, 4, 4, 4, 5, 5, 7, 9}
	b := BollingerBands(closes, 8, 1)

	assertClose(t, "Middle", b.Middle[8], 5, eps)
	assertClose(t, "Upper", b.Upper[8], 7, eps)
	assertClose(t, "Lower", b.Lower[8], 3, eps)
}

func TestBollingerBands_NotEnoughData(t *testing.T) {
	b := BollingerBands([]float64{1, 2}, 5, 2)
	assertSeries(t, "Upper", b.Upper, []float64{nan, nan}, 0)
}
