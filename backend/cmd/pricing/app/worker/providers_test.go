package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/pricing"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

// emptyPrices caches nothing: every day is requested from the provider
type emptyPrices struct{ pricing.Repository }

func (emptyPrices) GetRange(context.Context, uuid.UUID, time.Time, time.Time) (map[string]decimal.Decimal, error) {
	return map[string]decimal.Decimal{}, nil
}
func (emptyPrices) LastBefore(context.Context, uuid.UUID, time.Time) (decimal.Decimal, bool, error) {
	return decimal.Zero, false, nil
}

func (emptyPrices) Insert(context.Context, []pricing.Price) error { return nil }

type failingProvider struct {
	pricing.PriceProvider
	err error
}

func (p *failingProvider) Range(context.Context, string, string, time.Time, time.Time) (map[string]decimal.Decimal, error) {
	return nil, p.err
}

// TestProviderDown tests that the administrators are notified once per outage, from its second daily refresh
func TestProviderDown(t *testing.T) {
	engine, memory, _, _, _ := setup(t)
	provider := &failingProvider{}
	engine.Prices = func() pricing.Service {
		return pricing.NewService(emptyPrices{}, map[models.PriceSource]pricing.PriceProvider{models.PriceSourceCoinGecko: provider})
	}
	admin := uuid.New()
	memory.Admins = []uuid.UUID{admin}
	var sent []any
	engine.Notify = func(userID uuid.UUID, notificationType string, data any) {
		assert.Equal(t, admin, userID)
		assert.Equal(t, models.NotificationPriceProviderDown, notificationType)
		sent = append(sent, data)
	}
	start := day("2025-01-10").Add(22 * time.Hour)
	refresh := func(after time.Duration, err error) int {
		provider.err = err
		engine.Now = func() time.Time { return start.Add(after) }
		engine.RefreshAll(context.Background())
		return len(sent)
	}
	const d = 24 * time.Hour
	down := errors.New("HTTP 429")

	assert.Equal(t, 0, refresh(0, down), "may be temporary")
	assert.Equal(t, 0, refresh(time.Hour, down), "refreshed on demand")
	assert.Equal(t, 1, refresh(d, down))
	assert.Equal(t, map[string]any{"provider": "CoinGecko", "since": "2025-01-10"}, sent[0])
	assert.Equal(t, 1, refresh(2*d, down), "once per outage")
	refresh(3*d, nil)
	assert.Equal(t, 1, refresh(4*d, down), "a new outage starts")
	assert.Equal(t, 2, refresh(5*d, down))

	// a delisted asset is not an outage
	refresh(6*d, nil)
	refresh(7*d, pricing.ErrPriceUnavailable)
	assert.Equal(t, 2, refresh(9*d, pricing.ErrPriceUnavailable))

	// neither is a shutdown
	refresh(10*d, down)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	engine.Now = func() time.Time { return start.Add(12 * d) }
	engine.RefreshAll(ctx)
	assert.Len(t, sent, 2)
}
