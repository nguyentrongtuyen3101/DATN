package maintenance

import (
	"context"
	"fmt"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// minRetention: tick và nến 1m phải còn ít nhất khoảng này - job gộp nến quét lại tick của 24h gần nhất
// lúc khởi động và tính lại nến 1d từ các nến 1m trong ngày.
const minRetention = 48 * time.Hour

// RetentionPolicy: thời gian giữ dữ liệu, 0 = giữ mãi.
type RetentionPolicy struct {
	Prices  time.Duration            // tick thô (bảng prices)
	Candles map[string]time.Duration // theo timeframe, khung không có trong map = giữ mãi
}

// PurgeResult là số dòng đã xoá trong 1 lượt.
type PurgeResult struct {
	Prices  int64
	Candles map[string]int64
}

func (r PurgeResult) Total() int64 {
	total := r.Prices
	for _, n := range r.Candles {
		total += n
	}
	return total
}

// PurgeOldDataUsecase xoá dữ liệu giá cũ để DB không phình vô hạn (~500 cặp crypto ghi ~700 nghìn tick / ngày).
type PurgeOldDataUsecase struct {
	repo   domain.RetentionRepository
	policy RetentionPolicy
	now    func() time.Time
}

// NewPurgeOldDataUsecase: thời gian giữ ngắn hơn minRetention của tick / nến 1m được nâng lên minRetention.
func NewPurgeOldDataUsecase(repo domain.RetentionRepository, policy RetentionPolicy) *PurgeOldDataUsecase {
	clamp := func(d time.Duration) time.Duration {
		if d > 0 && d < minRetention {
			return minRetention
		}
		return d
	}
	candles := make(map[string]time.Duration, len(policy.Candles))
	for tf, d := range policy.Candles {
		if d > 0 {
			candles[tf] = d
		}
	}
	if d, ok := candles[domain.Timeframes[0].Name]; ok {
		candles[domain.Timeframes[0].Name] = clamp(d)
	}
	return &PurgeOldDataUsecase{
		repo:   repo,
		policy: RetentionPolicy{Prices: clamp(policy.Prices), Candles: candles},
		now:    time.Now,
	}
}

// Policy trả về chính sách sau khi đã chuẩn hoá (để ghi log lúc khởi động).
func (uc *PurgeOldDataUsecase) Policy() RetentionPolicy { return uc.policy }

// Run xoá dữ liệu quá hạn của từng mã. Lỗi giữa chừng thì dừng, phần còn lại được dọn ở lượt sau.
func (uc *PurgeOldDataUsecase) Run(ctx context.Context) (PurgeResult, error) {
	result := PurgeResult{Candles: map[string]int64{}}
	if uc.policy.Prices == 0 && len(uc.policy.Candles) == 0 {
		return result, nil
	}

	ids, err := uc.repo.ListSymbolIDs(ctx)
	if err != nil {
		return result, apperror.Internal("Không lấy được danh sách mã để dọn dữ liệu", err)
	}

	now := uc.now()
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if uc.policy.Prices > 0 {
			n, err := uc.repo.DeletePricesBefore(ctx, id, now.Add(-uc.policy.Prices))
			if err != nil {
				return result, apperror.Internal("Không xoá được tick cũ", err)
			}
			result.Prices += n
		}
		for tf, keep := range uc.policy.Candles {
			n, err := uc.repo.DeleteCandlesBefore(ctx, id, tf, now.Add(-keep))
			if err != nil {
				return result, apperror.Internal(fmt.Sprintf("Không xoá được nến %s cũ", tf), err)
			}
			result.Candles[tf] += n
		}
	}
	return result, nil
}
