package domain

import (
	"context"
	"time"
)

type Prediction struct {
	ID             string
	SymbolID       string
	ModelName      string
	TargetTime     time.Time
	PredictedPrice float64
	Confidence     float64
	CreatedAt      time.Time
}

type PredictionRepository interface {
	Save(ctx context.Context, p *Prediction) error
	FindBySymbol(ctx context.Context, symbolID string) ([]Prediction, error)
}
