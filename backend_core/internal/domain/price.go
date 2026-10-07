package domain

import (
	"context"
	"time"
)

type Price struct {
	ID         string
	SymbolID   string
	Price      float64
	Volume     float64
	Source     string
	RecordedAt time.Time
}

type PriceRepository interface {
	Save(ctx context.Context, p *Price) error
	FindLatest(ctx context.Context, symbolID string) (*Price, error)
}
