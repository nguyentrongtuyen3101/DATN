package domain

import (
	"context"
	"time"
)

type Candle struct {
	ID         string
	SymbolID   string
	Timeframe  string
	OpenTime   time.Time
	OpenPrice  float64
	HighPrice  float64
	LowPrice   float64
	ClosePrice float64
	Volume     float64
}

// Timeframe là khung thời gian của nến. Name lưu vào cột candles.timeframe (VARCHAR(5)).
type Timeframe struct {
	Name     string
	Duration time.Duration
}

var (
	Timeframe1m = Timeframe{Name: "1m", Duration: time.Minute}
	Timeframe5m = Timeframe{Name: "5m", Duration: 5 * time.Minute}
	Timeframe1h = Timeframe{Name: "1h", Duration: time.Hour}
	Timeframe1d = Timeframe{Name: "1d", Duration: 24 * time.Hour}
)

// Timeframes theo thứ tự từ nhỏ tới lớn - khung đầu tiên là khung gốc gộp trực tiếp từ prices.
var Timeframes = []Timeframe{Timeframe1m, Timeframe5m, Timeframe1h, Timeframe1d}

func ParseTimeframe(name string) (Timeframe, bool) {
	for _, tf := range Timeframes {
		if tf.Name == name {
			return tf, true
		}
	}
	return Timeframe{}, false
}

type CandleRepository interface {
	Save(ctx context.Context, c *Candle) error
	FindRange(ctx context.Context, symbolID, timeframe string, from, to time.Time) ([]Candle, error)
	// FindLatest trả về tối đa limit nến mới nhất, sắp xếp cũ -> mới.
	FindLatest(ctx context.Context, symbolID, timeframe string, limit int) ([]Candle, error)

	// AggregateFromPrices gộp tick trong prices thành nến khung tf, chỉ tính lại các khung
	// có tick được ghi sau since. Trả về số nến đã ghi.
	AggregateFromPrices(ctx context.Context, tf Timeframe, since time.Time) (int64, error)
	// RollupFromCandles gộp nến khung base thành khung tf lớn hơn, chỉ tính lại các khung
	// có tick được ghi sau since. Khung base phải được gộp xong trước trong cùng lượt.
	RollupFromCandles(ctx context.Context, base, tf Timeframe, since time.Time) (int64, error)
}
