package analytics

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// AnomalyRules: ngưỡng coi 1 nến 5 phút là bất thường so với ~48 nến trước của CHÍNH mã đó.
type AnomalyRules struct {
	MinPrevBars int     // ít nến để so hơn mức này thì bỏ qua (mã mới / vừa mất dữ liệu)
	VolumeRatio float64 // khối lượng >= chừng này lần trung bình
	ZScore      float64 // |return| >= chừng này lần độ lệch chuẩn thường ngày
	// Giá trị giao dịch tối thiểu của nến (giá x khối lượng) để xét đột biến khối lượng: mã quá ít giao dịch
	// thì gấp 5 lần "gần như 0" vẫn là ít, không đáng chú ý. Chỉ số không xét khối lượng.
	MinBarValue map[string]float64
	// % thay đổi tối thiểu để xét biến động giá: mã thường ngày gần như đứng giá thì nhích 1 bước giá đã có z lớn
	MinMovePct map[string]float64
}

var DefaultAnomalyRules = AnomalyRules{
	MinPrevBars: 24,
	VolumeRatio: 5,
	ZScore:      4,
	MinBarValue: map[string]float64{domain.AssetTypeCrypto: 20_000, domain.AssetTypeStock: 500_000_000},
	MinMovePct:  map[string]float64{domain.AssetTypeCrypto: 1, domain.AssetTypeStock: 2, domain.AssetTypeIndex: 0.5},
}

// DetectAnomalies lọc ra các nến bất thường, nổi bật nhất lên trước.
func DetectAnomalies(stats []domain.AnomalyStat, rules AnomalyRules) []domain.Anomaly {
	var out []domain.Anomaly
	for _, st := range stats {
		if st.PrevBarCount < rules.MinPrevBars {
			continue
		}
		a := domain.Anomaly{Symbol: st.Symbol, OpenTime: st.OpenTime, Close: st.Close}

		if minValue, ok := rules.MinBarValue[st.Symbol.AssetType]; ok && st.AvgPrevVol != nil && *st.AvgPrevVol > 0 {
			ratio := st.Volume / *st.AvgPrevVol
			a.VolumeRatio = &ratio
			if ratio >= rules.VolumeRatio && st.Close*st.Volume >= minValue {
				a.Kinds = append(a.Kinds, domain.AnomalyVolumeSpike)
				a.Severity = math.Max(a.Severity, ratio/rules.VolumeRatio)
			}
		}
		if st.Return != nil {
			pct := (math.Exp(*st.Return) - 1) * 100
			a.ReturnPct = &pct
			if st.StdPrevRet != nil && *st.StdPrevRet > 0 {
				z := *st.Return / *st.StdPrevRet
				a.ZScore = &z
				if math.Abs(z) >= rules.ZScore && math.Abs(pct) >= rules.MinMovePct[st.Symbol.AssetType] {
					a.Kinds = append(a.Kinds, domain.AnomalyPriceMove)
					a.Severity = math.Max(a.Severity, math.Abs(z)/rules.ZScore)
				}
			}
		}
		if len(a.Kinds) > 0 {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity > out[j].Severity })
	return out
}

const (
	DefaultAnomalyLimit = 12
	MaxAnomalyLimit     = 50
	anomalyCacheTTL     = time.Minute
	// Nến 5 phút coi là đã đóng khi mở trước (bây giờ - 5 phút - thời gian chờ gộp nến); chỉ xét nến trong 20 phút gần nhất
	anomalyClosedGrace = 6 * time.Minute
	anomalyFreshWindow = 20 * time.Minute
)

// AnomaliesUsecase: biến động bất thường gần nhất trên toàn thị trường (trang chủ). Kết quả đệm 1 phút:
// nến 5 phút chỉ đổi vài phút / lần mà truy vấn quét nến của mọi mã.
type AnomaliesUsecase struct {
	repo  domain.AnalysisRepository
	rules AnomalyRules
	now   func() time.Time

	mu       sync.Mutex
	cached   []domain.Anomaly
	cachedAt time.Time
}

func NewAnomaliesUsecase(repo domain.AnalysisRepository) *AnomaliesUsecase {
	return &AnomaliesUsecase{repo: repo, rules: DefaultAnomalyRules, now: time.Now}
}

func (uc *AnomaliesUsecase) Handle(ctx context.Context, limit int) ([]domain.Anomaly, error) {
	if limit <= 0 {
		limit = DefaultAnomalyLimit
	}
	limit = min(limit, MaxAnomalyLimit)

	uc.mu.Lock()
	defer uc.mu.Unlock()
	now := uc.now()
	if uc.cachedAt.IsZero() || now.Sub(uc.cachedAt) > anomalyCacheTTL {
		stats, err := uc.repo.RecentAnomalyStats(ctx, now.Add(-anomalyClosedGrace), now.Add(-anomalyFreshWindow))
		if err != nil {
			return nil, apperror.Internal("Không lấy được biến động bất thường", err)
		}
		uc.cached, uc.cachedAt = DetectAnomalies(stats, uc.rules), now
	}
	return uc.cached[:min(limit, len(uc.cached))], nil
}
