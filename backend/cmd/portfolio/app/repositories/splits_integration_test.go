package repositories_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/alerts"
	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/compute"
	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/pricing"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// splitProvider publishes closes adjusted for a 10:1 split
type splitProvider struct{ pricing.PriceProvider }

func (splitProvider) RangeWithSplits(_ context.Context, _ string, start, _ time.Time) (map[string]decimal.Decimal, []pricing.Split, error) {
	closes := map[string]decimal.Decimal{}
	for day, value := range map[string]int64{"2024-06-05": 120, "2024-06-06": 121, "2024-06-07": 120, "2024-06-10": 122, "2024-06-11": 123} {
		if day >= start.Format(pricing.DateLayout) {
			closes[day] = decimal.NewFromInt(value)
		}
	}
	return closes, []pricing.Split{{Date: time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC), Ratio: decimal.NewFromInt(10)}}, nil
}

// TestPostgresIntegration_Splits follows a split from the provider to the snapshots and the alerts
func TestPostgresIntegration_Splits(t *testing.T) {
	dsn := os.Getenv("FIHUB_TEST_POSTGRES_DSN")
	if dsn == "" || testing.Short() {
		t.Skip("FIHUB_TEST_POSTGRES_DSN not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}

	userID, brokerID, accountID, assetID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO users (id, email, password, updated_at) VALUES ($1, $2, 'x', NOW())`, userID, userID.String()+"@test")
	exec(`INSERT INTO brokers (id, name, disabled) VALUES ($1, $2, false)`, brokerID, "Splits "+brokerID.String()[:8])
	exec(`INSERT INTO accounts (id, user_id, broker_id, name, type) VALUES ($1, $2, $3, 'CTO', 'cto')`, accountID, userID, brokerID)
	exec(`INSERT INTO assets (id, symbol, name, type, quote_currency, price_source, price_source_id)
		VALUES ($1, $2, 'Split', 'stock', 'EUR', 'yahoo', 'SPLIT')`, assetID, "S"+assetID.String()[:8])
	defer func() {
		for _, q := range []string{`DELETE FROM transactions WHERE account_id = $1`, `DELETE FROM accounts WHERE id = $1`} {
			_, _ = db.Exec(q, accountID)
		}
		_, _ = db.Exec(`DELETE FROM assets WHERE id = $1`, assetID)
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID)
	}()
	insertTx := func(date, typ, quantity, price string) {
		exec(`INSERT INTO transactions (id, user_id, broker_id, account_id, asset_id, date, transaction_type,
				quantity, price, price_unit, currency, fee, fee_currency, source)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 0, 'EUR', 0, 'EUR', 'manual')`,
			uuid.New(), userID, brokerID, accountID, assetID, date, typ, quantity, price)
	}
	insertTx("2024-06-05T00:00:00Z", "BUY", "10", "12000")
	// closes cached before the split: not adjusted for it
	for day, value := range map[string]string{"2024-06-05": "1200", "2024-06-06": "1210", "2024-06-07": "1200"} {
		exec(`INSERT INTO asset_prices (asset_id, price_date, close, currency, source) VALUES ($1, $2, $3, 'EUR', 'yahoo')`, assetID, day, value)
	}
	exec(`DELETE FROM portfolio_dirty WHERE user_id = $1`, userID)

	sourceID, currency := "SPLIT", "EUR"
	from, to := time.Date(2024, 6, 5, 0, 0, 0, 0, time.UTC), time.Date(2024, 6, 11, 0, 0, 0, 0, time.UTC)
	service := pricing.NewServiceWithClock(pricing.NewPostgresRepository(db),
		map[models.PriceSource]pricing.PriceProvider{models.PriceSourceYahoo: splitProvider{}}, func() time.Time { return to })
	closes, err := service.Closes(ctx, pricing.Asset{ID: assetID, PriceSource: models.PriceSourceYahoo, PriceSourceID: &sourceID,
		QuoteCurrency: &currency}, from, to)
	require.NoError(t, err)
	assert.Equal(t, "121", closes["2024-06-06"].String(), "the cached closes are adjusted")
	var stored decimal.Decimal
	require.NoError(t, db.Get(&stored, `SELECT close FROM asset_prices WHERE asset_id = $1 AND price_date = '2024-06-06'`, assetID))
	assert.True(t, decimal.NewFromInt(121).Equal(stored), stored.String())
	exec(`UPDATE asset_splits SET ratio = 9 WHERE asset_id = $1`, assetID)
	exec(`DELETE FROM portfolio_dirty WHERE user_id = $1`, userID)
	exec(`UPDATE asset_splits SET ratio = 10 WHERE asset_id = $1`, assetID)
	var dirty time.Time
	require.NoError(t, db.Get(&dirty, `SELECT from_date FROM portfolio_dirty WHERE account_id = $1`, accountID))
	assert.Equal(t, "2024-06-05", dirty.Format(pricing.DateLayout), "a split alone marks the portfolio")

	repo, alertsRepo := repositories.NewPostgres(db), alerts.NewPostgres(db)
	unrecorded := func() []alerts.UnrecordedSplit {
		t.Helper()
		result, _, err := compute.Run(ctx, repo, nil, userID, "EUR", from, to)
		require.NoError(t, err)
		require.NoError(t, repo.SaveSnapshots(ctx, userID, from, "EUR", result))
		list, err := alertsRepo.UnrecordedSplits(ctx)
		require.NoError(t, err)
		own := []alerts.UnrecordedSplit{}
		for _, s := range list {
			if s.UserID == userID {
				own = append(own, s)
			}
		}
		return own
	}
	missing := unrecorded()
	require.Len(t, missing, 1)
	assert.Equal(t, "10", missing[0].Held.String())
	assert.Equal(t, "10", missing[0].Ratio.String())

	insertTx("2024-06-10T00:00:00Z", "SPLIT", "90", "0")
	assert.Empty(t, unrecorded(), "recorded")
	accounts, err := repo.AccountSnapshots(ctx, repositories.SnapshotFilter{UserID: userID})
	require.NoError(t, err)
	values := map[string]string{}
	for _, a := range accounts {
		values[a.Date.Format(pricing.DateLayout)] = a.MarketValue.String()
	}
	assert.Equal(t, map[string]string{"2024-06-05": "12000", "2024-06-06": "12100", "2024-06-07": "12000", "2024-06-08": "12000",
		"2024-06-09": "12000", "2024-06-10": "12200", "2024-06-11": "12200"}, values)

	moves, err := alertsRepo.PriceMoves(ctx, userID, from)
	require.NoError(t, err)
	require.NotEmpty(t, moves)
	for _, m := range moves {
		assert.InDelta(t, m.PrevPrice, m.Price, m.Price*0.02, "no strong move on the split (%s)", m.Date)
	}
	recap, err := alertsRepo.(alerts.RecapRepository).AssetMoves(ctx, userID, from, to)
	require.NoError(t, err)
	require.Len(t, recap, 1)
	assert.InDelta(t, 120, recap[0].StartPrice, 0.01)

	// the asset now follows the quote with a coefficient: its cached closes are rescaled, its units are not split
	exec(`DELETE FROM portfolio_dirty WHERE user_id = $1`, userID)
	exec(`UPDATE assets SET price_coefficient = 0.5 WHERE id = $1`, assetID)
	require.NoError(t, db.Get(&stored, `SELECT close FROM asset_prices WHERE asset_id = $1 AND price_date = '2024-06-06'`, assetID))
	assert.Equal(t, "60.5", stored.String())
	require.NoError(t, db.Get(&dirty, `SELECT from_date FROM portfolio_dirty WHERE account_id = $1`, accountID))
	assert.Equal(t, "2024-06-05", dirty.Format(pricing.DateLayout))
	exec(`DELETE FROM transactions WHERE account_id = $1 AND transaction_type = 'SPLIT'`, accountID)
	assert.Empty(t, unrecorded(), "no split to record")
	accounts, err = repo.AccountSnapshots(ctx, repositories.SnapshotFilter{UserID: userID})
	require.NoError(t, err)
	require.NotEmpty(t, accounts)
	assert.Equal(t, "600", accounts[0].MarketValue.String(), "10 units at 120 x 0.5, before the split too")
	exec(`UPDATE assets SET price_coefficient = 1 WHERE id = $1`, assetID)
	require.NoError(t, db.Get(&stored, `SELECT close FROM asset_prices WHERE asset_id = $1 AND price_date = '2024-06-06'`, assetID))
	assert.Equal(t, "121", stored.String())
}
