package market

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type stubSymbolRepo struct {
	domain.SymbolRepository
	symbol *domain.Symbol
	err    error
}

func (s *stubSymbolRepo) FindByTicker(context.Context, string) (*domain.Symbol, error) {
	return s.symbol, s.err
}

type stubPredictionRepo struct {
	gotSymbolID     string
	gotSince        time.Time
	gotNow          time.Time
	gotCreatedSince time.Time
	gotLimit        int
}

func (s *stubPredictionRepo) Accuracy(_ context.Context, symbolID string, from, to time.Time) (*domain.PredictionAccuracy, error) {
	s.gotSymbolID, s.gotSince, s.gotNow = symbolID, from, to
	return &domain.PredictionAccuracy{}, nil
}

func (s *stubPredictionRepo) TopSignals(_ context.Context, now, createdSince time.Time, limit int) ([]domain.PredictionSignal, error) {
	s.gotNow, s.gotCreatedSince, s.gotLimit = now, createdSince, limit
	return nil, nil
}

func (s *stubPredictionRepo) FindRecent(_ context.Context, symbolID string, since time.Time) ([]domain.Prediction, error) {
	s.gotSymbolID, s.gotSince = symbolID, since
	return []domain.Prediction{{SymbolID: symbolID}}, nil
}

func TestGetPredictions_WindowDefaultsAndCap(t *testing.T) {
	now := time.Date(2026, 10, 11, 10, 0, 0, 0, time.UTC)
	cases := []struct{ hours, wantHours int }{{0, DefaultPredictionHours}, {6, 6}, {10_000, MaxPredictionHours}}
	for _, tc := range cases {
		preds := &stubPredictionRepo{}
		uc := NewGetPredictionsUsecase(&stubSymbolRepo{symbol: &domain.Symbol{ID: "s-btc"}}, preds)
		uc.now = func() time.Time { return now }

		if _, err := uc.Handle(context.Background(), GetPredictionsInput{Ticker: "BTCUSDT", Hours: tc.hours}); err != nil {
			t.Fatal(err)
		}
		if want := now.Add(-time.Duration(tc.wantHours) * time.Hour); !preds.gotSince.Equal(want) || preds.gotSymbolID != "s-btc" {
			t.Errorf("hours=%d: since=%s symbol=%s, muốn since=%s", tc.hours, preds.gotSince, preds.gotSymbolID, want)
		}
	}
}

func TestGetPredictions_FromOverridesHoursAndIsCapped(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	friday := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) // 10 ngày trước: quá 7 ngày của Hours nhưng vẫn lấy được
	tooOld := now.AddDate(0, -3, 0)
	cases := []struct {
		name string
		from time.Time
		want time.Time
	}{
		{"from 10 ngày trước", friday, friday},
		{"from quá xa bị chặn", tooOld, now.Add(-MaxPredictionLookback)},
	}
	for _, tc := range cases {
		preds := &stubPredictionRepo{}
		uc := NewGetPredictionsUsecase(&stubSymbolRepo{symbol: &domain.Symbol{ID: "s-vhm"}}, preds)
		uc.now = func() time.Time { return now }

		from := tc.from
		if _, err := uc.Handle(context.Background(), GetPredictionsInput{Ticker: "VHM", Hours: 6, From: &from}); err != nil {
			t.Fatal(err)
		}
		if !preds.gotSince.Equal(tc.want) {
			t.Errorf("%s: since=%s, muốn %s", tc.name, preds.gotSince, tc.want)
		}
	}
}

func TestGetPredictions_UnknownSymbolIsNotFound(t *testing.T) {
	uc := NewGetPredictionsUsecase(&stubSymbolRepo{err: domain.ErrNotFound}, &stubPredictionRepo{})
	_, err := uc.Handle(context.Background(), GetPredictionsInput{Ticker: "XYZ"})
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperror.CodeNotFound {
		t.Errorf("muốn NotFound, nhận %v", err)
	}
}
