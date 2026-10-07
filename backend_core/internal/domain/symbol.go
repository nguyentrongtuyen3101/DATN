package domain

import "context"

type Symbol struct {
	ID        string
	Ticker    string
	Name      string
	AssetType string
	Exchange  string
	IsActive  bool
}

type SymbolRepository interface {
	FindByTicker(ctx context.Context, ticker string) (*Symbol, error)
	FindAllActive(ctx context.Context) ([]Symbol, error)
	Create(ctx context.Context, s *Symbol) error
	Upsert(ctx context.Context, s *Symbol) error
}
