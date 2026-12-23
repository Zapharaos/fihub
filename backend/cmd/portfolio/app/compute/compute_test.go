package compute

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRates returns a constant rate for every pair and day requested
type fakeRates struct {
	requested []string
}

func (f *fakeRates) Rates(_ context.Context, from, to string, days []time.Time) (map[string]decimal.Decimal, error) {
	f.requested = append(f.requested, from+"/"+to)
	out := map[string]decimal.Decimal{}
	for _, d := range days {
		out[d.Format(portfolio.DateLayout)] = decimal.RequireFromString("0.5")
	}
	return out, nil
}

// TestRun_Split tests that the value does not change on a split: the closes of a provider are adjusted for it, the
// quantities are not; a manual price is used as is
func TestRun_Split(t *testing.T) {
	user, account, asset := uuid.New(), uuid.New(), uuid.New()
	buy := time.Date(2024, 6, 7, 0, 0, 0, 0, time.UTC)
	split := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	for source, before := range map[models.PriceSource]string{models.PriceSourceYahoo: "120", models.PriceSourceManual: "1200"} {
		repo := repositories.NewMemory()
		repo.Data[user] = repositories.Inputs{
			Accounts: []portfolio.Account{{ID: account, Type: models.AccountTypeCTO}},
			Assets:   []portfolio.Asset{{ID: asset, Symbol: "NVDA", Type: models.AssetStock, QuoteCurrency: "EUR"}},
			Txs: []portfolio.Tx{
				{ID: uuid.New(), AccountID: account, AssetID: asset, Date: buy, Type: models.BUY,
					Quantity: decimal.NewFromInt(10), Price: decimal.NewFromInt(12000), Currency: "EUR"},
				{ID: uuid.New(), AccountID: account, AssetID: asset, Date: split, Type: models.SPLIT,
					Quantity: decimal.NewFromInt(90), Currency: "EUR"},
			},
		}
		repo.CloseRows = []repositories.Close{
			{AssetID: asset, Date: buy, Close: decimal.RequireFromString(before), Currency: "EUR", Source: source},
			{AssetID: asset, Date: split, Close: decimal.NewFromInt(120), Currency: "EUR", Source: source},
		}
		repo.SplitRows = []repositories.Split{{AssetID: asset, Date: split, Ratio: decimal.NewFromInt(10)}}
		result, _, err := Run(context.Background(), repo, &fakeRates{}, user, "EUR", buy, split)
		require.NoError(t, err)
		require.Len(t, result.Accounts, 4)
		for _, a := range result.Accounts {
			assert.Equal(t, "12000", a.MarketValue.String(), "%s %s", source, a.Date)
		}
	}
}

func TestRun(t *testing.T) {
	repo := repositories.NewMemory()
	user, account, stock, usdt := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	day := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	repo.Data[user] = repositories.Inputs{
		Accounts: []portfolio.Account{{ID: account, Type: models.AccountTypeExchange}},
		Assets: []portfolio.Asset{{ID: stock, Symbol: "AAPL", Type: models.AssetStock, QuoteCurrency: "USD"},
			{ID: usdt, Symbol: "USDT", Type: models.AssetCrypto}},
		Txs: []portfolio.Tx{
			{ID: uuid.New(), AccountID: account, AssetID: stock, Date: day, Type: models.BUY,
				Quantity: decimal.NewFromInt(1), Price: decimal.NewFromInt(100), Currency: "USD"},
			{ID: uuid.New(), AccountID: account, AssetID: usdt, Date: day, Type: models.BUY,
				Quantity: decimal.NewFromInt(10), Price: decimal.NewFromInt(10), Currency: "USD"},
			{ID: uuid.New(), AccountID: account, AssetID: stock, Date: day.Add(time.Hour), Type: models.BUY,
				Quantity: decimal.RequireFromString("0.1"), Price: decimal.NewFromInt(10), Currency: "USDT"},
		},
	}
	repo.CloseRows = []repositories.Close{{AssetID: usdt, Date: day, Close: decimal.NewFromInt(1), Currency: "USD"}}
	rates := &fakeRates{}
	result, inputs, err := Run(context.Background(), repo, rates, user, "EUR", day, day)
	require.NoError(t, err)
	assert.Len(t, inputs.Txs, 3)
	assert.Equal(t, []string{"USD/EUR"}, rates.requested, "only the fiat currencies are requested")
	require.Len(t, result.Accounts, 1)
	// AAPL (no close): 1.1 units at the last unit price 100 USDT, USDT at 1 USD, USD at 0.5 = 55; USDT: 10 at 1 USD = 5
	assert.True(t, decimal.NewFromInt(60).Equal(result.Accounts[0].MarketValue), result.Accounts[0].MarketValue.String())
	assert.Empty(t, result.Warnings, "USDT amounts are converted through the USDT close: %v", result.Warnings)

	// no transaction
	result, _, err = Run(context.Background(), repo, rates, uuid.New(), "EUR", day, day)
	require.NoError(t, err)
	assert.Empty(t, result.Accounts)
	assert.True(t, FirstDay(nil).IsZero())
}
