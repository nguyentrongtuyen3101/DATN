package domain

import (
	"context"
	"time"
)

// RetentionRepository xoá dữ liệu giá cũ theo từng mã - mỗi lần xoá đi theo index (symbol_id, thời gian)
// thay vì quét cả bảng.
type RetentionRepository interface {
	ListSymbolIDs(ctx context.Context) ([]string, error)
	DeletePricesBefore(ctx context.Context, symbolID string, before time.Time) (int64, error)
	DeleteCandlesBefore(ctx context.Context, symbolID, timeframe string, before time.Time) (int64, error)
}
