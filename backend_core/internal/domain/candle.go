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

type CandleRepository interface {
	Save(ctx context.Context, c *Candle) error
	FindRange(ctx context.Context, symbolID, timeframe string, from, to time.Time) ([]Candle, error)
}
