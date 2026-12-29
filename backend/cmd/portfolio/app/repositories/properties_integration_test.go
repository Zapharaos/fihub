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

// TestPropertiesIntegration runs against a migrated database (FIHUB_TEST_POSTGRES_DSN), e.g. in the migrations CI job
func TestPropertiesIntegration(t *testing.T) {
	dsn := os.Getenv("FIHUB_TEST_POSTGRES_DSN")
	if dsn == "" || testing.Short() {
		t.Skip("FIHUB_TEST_POSTGRES_DSN not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	ctx, d := context.Background(), decimal.RequireFromString
	userID, otherID := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{userID, otherID} {
		_, err = db.Exec(`INSERT INTO users (id, email, password, updated_at) VALUES ($1, $2, 'x', NOW())`, id, id.String()+"@test")
		require.NoError(t, err)
	}
	repo := NewPropertiesPostgres(db)

	property := models.Property{PropertyInput: models.PropertyInput{Name: "Flat", Currency: "EUR", PurchasedOn: "2020-06-15", PurchasePrice: d("200000"),
		Fees: d("15000"), Share: d("50"), Valuations: []models.PropertyValuation{{Date: "2021-01-01", Value: d("210000")}, {Date: "2022-01-01", Value: d("220000")}}}}
	property.ID, err = repo.SaveProperty(ctx, userID, property)
	require.NoError(t, err)
	sold := "2025-01-31"
	property.SoldOn, property.Valuations = &sold, property.Valuations[1:]
	_, err = repo.SaveProperty(ctx, userID, property)
	require.NoError(t, err)
	properties, err := repo.ListProperties(ctx, userID)
	require.NoError(t, err)
	require.Len(t, properties, 1)
	assert.Equal(t, "2020-06-15", properties[0].PurchasedOn)
	assert.Equal(t, sold, *properties[0].SoldOn)
	require.Len(t, properties[0].Valuations, 1, "replaced")
	assert.Equal(t, "2022-01-01", properties[0].Valuations[0].Date)

	loan := models.Loan{LoanInput: models.LoanInput{PropertyID: &property.ID, Name: "Mortgage", Currency: "EUR", Amount: d("180000"), Rate: d("1.45"),
		StartedOn: "2020-06-15", Months: 240, Share: d("50"), Changes: []models.LoanChange{{Date: "2021-06-15", Repaid: d("5000")}}}}
	loan.ID, err = repo.SaveLoan(ctx, userID, loan)
	require.NoError(t, err)

	rate := d("1.1")
	loan.Changes = []models.LoanChange{{Date: "2022-06-15", Repaid: d("10000"), KeepPayment: true}, {Date: "2023-06-15", Repaid: d("0"), Rate: &rate}}
	_, err = repo.SaveLoan(ctx, userID, loan)
	require.NoError(t, err)

	// another user sees and changes nothing
	_, err = repo.SaveProperty(ctx, otherID, property)
	assert.ErrorIs(t, err, models.ErrPropertyNotFound)
	assert.ErrorIs(t, repo.DeleteProperty(ctx, otherID, property.ID), models.ErrPropertyNotFound)
	_, err = repo.SaveLoan(ctx, otherID, models.Loan{LoanInput: loan.LoanInput})
	assert.ErrorIs(t, err, models.ErrPropertyNotFound, "linked to the property of someone else")
	stolen := loan
	stolen.PropertyID = nil
	_, err = repo.SaveLoan(ctx, otherID, stolen)
	assert.ErrorIs(t, err, models.ErrLoanNotFound)
	assert.ErrorIs(t, repo.DeleteLoan(ctx, otherID, loan.ID), models.ErrLoanNotFound)
	properties, err = repo.ListProperties(ctx, otherID)
	require.NoError(t, err)
	assert.Empty(t, properties)

	// the loan outlives its property
	require.NoError(t, repo.DeleteProperty(ctx, userID, property.ID))
	loans, err := repo.ListLoans(ctx, userID)
	require.NoError(t, err)
	require.Len(t, loans, 1)
	assert.Nil(t, loans[0].PropertyID)
	require.Len(t, loans[0].Changes, 2, "replaced")
	assert.Equal(t, "2022-06-15", loans[0].Changes[0].Date)
	assert.True(t, loans[0].Changes[0].KeepPayment)
	assert.Nil(t, loans[0].Changes[0].Rate)
	assert.Equal(t, "1.1", loans[0].Changes[1].Rate.String())
	assert.Nil(t, loans[0].Payment)
	assert.Equal(t, "2020-06-15", loans[0].StartedOn)
	require.NoError(t, repo.DeleteLoan(ctx, userID, loan.ID))
}
