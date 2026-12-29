package repositories

import (
	"context"
	"os"
	"testing"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGoalsIntegration runs against a migrated database (FIHUB_TEST_POSTGRES_DSN), e.g. in the migrations CI job
func TestGoalsIntegration(t *testing.T) {
	dsn := os.Getenv("FIHUB_TEST_POSTGRES_DSN")
	if dsn == "" || testing.Short() {
		t.Skip("FIHUB_TEST_POSTGRES_DSN not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	ctx, d := context.Background(), decimal.RequireFromString
	userID, otherID, brokerID := uuid.New(), uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO brokers (id, name) VALUES ($1, $2)`, brokerID, brokerID.String())
	require.NoError(t, err)
	accounts := map[uuid.UUID]uuid.UUID{}
	for _, id := range []uuid.UUID{userID, otherID} {
		_, err = db.Exec(`INSERT INTO users (id, email, password, updated_at) VALUES ($1, $2, 'x', NOW())`, id, id.String()+"@test")
		require.NoError(t, err)
		accounts[id] = uuid.New()
		_, err = db.Exec(`INSERT INTO accounts (id, user_id, broker_id, name) VALUES ($1, $2, $3, 'Account')`, accounts[id], id, brokerID)
		require.NoError(t, err)
	}
	repo := NewGoalsPostgres(db)

	goal := models.Goal{GoalInput: models.GoalInput{Name: "House", Currency: "EUR", Target: d("100000"), TargetDate: "2035-01-01", ReturnRate: d("4"),
		Inflation: d("2"), AccountIDs: []uuid.UUID{accounts[userID]}}}
	goal.ID, err = repo.SaveGoal(ctx, userID, goal)
	require.NoError(t, err)
	monthly := d("500")
	goal.Monthly = &monthly
	_, err = repo.SaveGoal(ctx, userID, goal)
	require.NoError(t, err)

	// the account of someone else: nothing is saved
	stolen := goal
	stolen.Name, stolen.AccountIDs = "Stolen", []uuid.UUID{accounts[userID], accounts[otherID]}
	_, err = repo.SaveGoal(ctx, userID, stolen)
	assert.ErrorIs(t, err, models.ErrGoalAccountsInvalid)

	goals, err := repo.ListGoals(ctx, userID)
	require.NoError(t, err)
	require.Len(t, goals, 1)
	assert.Equal(t, "House", goals[0].Name)
	assert.Equal(t, "2035-01-01", goals[0].TargetDate)
	assert.Equal(t, "500", goals[0].Monthly.String())
	assert.Equal(t, goal.AccountIDs, goals[0].AccountIDs)

	// another user sees and changes nothing
	goals, err = repo.ListGoals(ctx, otherID)
	require.NoError(t, err)
	assert.Empty(t, goals)
	other := goal
	other.AccountIDs = nil
	_, err = repo.SaveGoal(ctx, otherID, other)
	assert.ErrorIs(t, err, models.ErrGoalNotFound)
	assert.ErrorIs(t, repo.DeleteGoal(ctx, otherID, goal.ID), models.ErrGoalNotFound)

	// a goal without account left does not count every account
	_, err = db.Exec(`DELETE FROM accounts WHERE id = $1`, accounts[userID])
	require.NoError(t, err)
	goals, err = repo.ListGoals(ctx, userID)
	require.NoError(t, err)
	assert.False(t, goals[0].AllAccounts)
	assert.Empty(t, goals[0].AccountIDs)
	require.NoError(t, repo.DeleteGoal(ctx, userID, goal.ID))
}
