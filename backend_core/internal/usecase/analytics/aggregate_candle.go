package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// watermarkOverlap: lượt sau quét lùi lại một đoạn so với thời điểm bắt đầu lượt trước,
// để tick commit sát lúc chuyển lượt (hoặc lệch giờ nhẹ giữa app và DB) không bị bỏ sót.
// Gộp trùng vài khung không sao vì candles được upsert.
const watermarkOverlap = 10 * time.Second

// AggregateCandleUsecase gộp tick thành nến theo lịch cron:
// prices -> nến 1m -> 5m -> 1h -> 1d: mỗi khung gộp từ khung liền trước (nến 1d = 24 nến 1h thay vì 1.440 nến 1m),
// không quét lại tick thô. OHLCV gộp được theo tầng: open đầu, close cuối, high max, low min, volume cộng.
type AggregateCandleUsecase struct {
	candleRepo domain.CandleRepository
	since      time.Time // chỉ tính lại các khung có tick được ghi sau mốc này
}

// NewAggregateCandleUsecase: lượt đầu tiên sau khi khởi động quét lại startupLookback,
// để bù các tick đã ghi nhưng chưa kịp gộp trước lần tắt service trước đó.
func NewAggregateCandleUsecase(candleRepo domain.CandleRepository, startupLookback time.Duration) *AggregateCandleUsecase {
	return &AggregateCandleUsecase{
		candleRepo: candleRepo,
		since:      time.Now().Add(-startupLookback),
	}
}

// Run chạy 1 lượt gộp, trả về tổng số nến đã ghi.
// Không an toàn khi gọi song song - cron được cấu hình SkipIfStillRunning để đảm bảo điều đó.
func (uc *AggregateCandleUsecase) Run(ctx context.Context) (int64, error) {
	runStart := time.Now()
	base := domain.Timeframes[0]

	total, err := uc.candleRepo.AggregateFromPrices(ctx, base, uc.since)
	if err != nil {
		return 0, apperror.Internal(fmt.Sprintf("Không gộp được nến %s", base.Name), err)
	}

	// Khung liền trước đã được tính lại trong chính lượt này (theo thứ tự) nên khung sau luôn dùng số mới
	prev := base
	for _, tf := range domain.Timeframes[1:] {
		n, err := uc.candleRepo.RollupFromCandles(ctx, prev, tf, uc.since)
		if err != nil {
			// Không dời mốc: lượt sau tính lại toàn bộ từ mốc cũ
			return total, apperror.Internal(fmt.Sprintf("Không gộp được nến %s", tf.Name), err)
		}
		total += n
		prev = tf
	}

	uc.since = runStart.Add(-watermarkOverlap)
	return total, nil
}
