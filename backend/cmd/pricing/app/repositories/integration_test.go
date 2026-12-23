package repositories

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresIntegration runs against a migrated database (FIHUB_TEST_POSTGRES_DSN), e.g. in the migrations CI job.
func TestPostgresIntegration(t *testing.T) {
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

	superadmin, reader, other := uuid.New(), uuid.New(), uuid.New()
	for user, permissions := range map[uuid.UUID][]string{superadmin: {"*", "admin.sync.read"}, reader: {"admin.sync.read"}, other: {"admin.audit.list"}} {
		role := uuid.New()
		exec(`INSERT INTO users (id, email, password, updated_at) VALUES ($1, $2, 'x', NOW())`, user, user.String()+"@test")
		exec(`INSERT INTO roles (id, name) VALUES ($1, $2)`, role, role.String())
		exec(`INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, user, role)
		for _, p := range permissions {
			exec(`INSERT INTO role_permissions (role_id, permission_id) SELECT $1, id FROM permissions WHERE value = $2`, role, p)
		}
		defer func() {
			_, _ = db.Exec(`DELETE FROM roles WHERE id = $1`, role)
			_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, user)
		}()
	}
	repo := NewPostgres(db)
	users, err := repo.UsersWithPermission(ctx, "admin.sync.read")
	require.NoError(t, err)
	count := map[uuid.UUID]int{}
	for _, u := range users {
		count[u]++
	}
	assert.Equal(t, 1, count[superadmin], "wildcard, once")
	assert.Equal(t, 1, count[reader])
	assert.Zero(t, count[other])

	// the sold asset does not count, its last close is older
	broker, account := uuid.New(), uuid.New()
	exec(`INSERT INTO brokers (id, name, disabled) VALUES ($1, $2, false)`, broker, "Pricing "+broker.String()[:8])
	exec(`INSERT INTO accounts (id, user_id, broker_id, name, type) VALUES ($1, $2, $3, 'A', 'cto')`, account, reader, broker)
	defer func() { _, _ = db.Exec(`DELETE FROM brokers WHERE id = $1`, broker) }()
	defer func() { _, _ = db.Exec(`DELETE FROM accounts WHERE id = $1`, account) }()
	exec(`INSERT INTO account_snapshots (user_id, account_id, snapshot_date, base_currency, market_value, cash, cost_basis,
			net_external_flow, income, dividends, interest, staking, fees, realized_pnl)
		VALUES ($1, $2, '1990-01-20', 'EUR', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)`, reader, account)
	for close, quantity := range map[string]int{"1990-01-10": 1, "1990-01-01": 0} {
		asset := uuid.New()
		exec(`INSERT INTO assets (id, symbol, name, type, price_source, price_source_id) VALUES ($1, $2, 'A', 'stock', 'yahoo', $2)`, asset, asset.String()[:8])
		defer func() { _, _ = db.Exec(`DELETE FROM assets WHERE id = $1`, asset) }()
		exec(`INSERT INTO asset_prices (asset_id, price_date, close, currency, source) VALUES ($1, $2, 1, 'EUR', 'yahoo')`, asset, close)
		exec(`INSERT INTO position_snapshots (user_id, account_id, asset_id, snapshot_date, quantity, currency, cost_basis,
				average_cost, cost_basis_base, average_cost_base, price, price_currency, priced, market_value, market_value_base,
				unrealized_pnl, realized_pnl, income, fees)
			VALUES ($1, $2, $3, '1990-01-20', $4, 'EUR', 0, 0, 0, 0, 0, 'EUR', true, 0, 0, 0, 0, 0, 0)`, reader, account, asset, quantity)
	}
	ages, err := repo.PriceAges(ctx, time.Date(1990, 1, 20, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, 10, ages["yahoo"])
}
