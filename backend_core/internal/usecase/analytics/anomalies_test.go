package analytics

import (
	"math"
	"testing"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

func f(v float64) *float64 { return &v }

func stat(ticker, assetType string, close, vol, avgVol, ret, std float64) domain.AnomalyStat {
	return domain.AnomalyStat{
		Symbol: domain.Symbol{Ticker: ticker, AssetType: assetType},
		Close:  close, Volume: vol, AvgPrevVol: f(avgVol), Return: f(ret), StdPrevRet: f(std), PrevBarCount: 48,
	}
}

func TestDetectAnomalies(t *testing.T) {
	stats := []domain.AnomalyStat{
		stat("VOL", "crypto", 10, 60_000, 5_000, 0.001, 0.002),    // KL gấp 12 lần, giá trị 600k USDT -> đột biến KL
		stat("TINY", "crypto", 0.01, 60_000, 5_000, 0.001, 0.002), // gấp 12 lần nhưng chỉ 600 USDT -> bỏ
		stat("JUMP", "crypto", 10, 5_000, 5_000, 0.03, 0.005),     // +3%, z = 6 -> biến động giá
		stat("CALM", "crypto", 10, 5_000, 5_000, 0.006, 0.001),    // z = 6 nhưng chỉ +0,6% (< 1%) -> bỏ
		stat("IDX", "index", 1700, 9e9, 1e8, 0.008, 0.001),        // chỉ số: không xét KL; +0,8%, z = 8 -> giá
		stat("FPT", "stock", 60_000, 200_000, 20_000, 0, 0.004),   // KL gấp 10, 12 tỉ VND -> đột biến KL
		{Symbol: domain.Symbol{Ticker: "NEW", AssetType: "crypto"}, Close: 1, Volume: 1e9, AvgPrevVol: f(1), PrevBarCount: 3},
	}
	got := DetectAnomalies(stats, DefaultAnomalyRules)

	var order []string
	for _, a := range got {
		order = append(order, a.Symbol.Ticker)
	}
	// Mức nổi bật: IDX z 8/4 = 2; VOL 12/5 = 2.4; FPT 10/5 = 2; JUMP 6/4 = 1.5
	want := []string{"VOL", "IDX", "FPT", "JUMP"}
	if len(order) != len(want) {
		t.Fatalf("phát hiện %v, muốn %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("thứ tự %v, muốn %v", order, want)
		}
	}
	if got[0].Kinds[0] != domain.AnomalyVolumeSpike || got[1].Kinds[0] != domain.AnomalyPriceMove {
		t.Errorf("loại sai: %v / %v", got[0].Kinds, got[1].Kinds)
	}
	if jump := got[3]; math.Abs(*jump.ReturnPct-(math.Exp(0.03)-1)*100) > 1e-9 {
		t.Errorf("returnPct = %v", *jump.ReturnPct)
	}
}
