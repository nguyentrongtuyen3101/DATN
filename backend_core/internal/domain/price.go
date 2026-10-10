package domain

import (
	"context"
	"time"
)

type Price struct {
	ID         string
	SymbolID   string
	Price      float64
	Open       *float64 // nil với index (chỉ có giá trị điểm)
	High       *float64
	Low        *float64
	Volume     float64
	Source     string
	RecordedAt time.Time
}

type PriceRepository interface {
	Save(ctx context.Context, p *Price) error
	FindLatest(ctx context.Context, symbolID string) (*Price, error)
}

// PriceTick là giá vừa nhận và lưu xong, đẩy realtime cho client đang xem mã đó.
type PriceTick struct {
	Ticker     string
	Price      float64
	Open       *float64 // nil với index
	High       *float64
	Low        *float64
	Volume     float64
	Source     string
	RecordedAt time.Time // thời điểm mở nến 1 phút (index: đầu phút của snapshot)
}

// PriceBroadcaster phát giá realtime (vd SSE) - usecase không cần biết ai đang nghe, nghe bằng gì.
type PriceBroadcaster interface {
	Publish(tick PriceTick)
}
