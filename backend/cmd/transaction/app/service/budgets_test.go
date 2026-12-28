package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/transaction/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBudgets serves a budget for the groceries and remembers the alerts sent
type fakeBudgets struct {
	fakeSpending
	budget string
	sent   map[string]bool
}

func (f *fakeBudgets) BudgetUsers(uuid.NullUUID) ([]models.BudgetUser, error) {
	return []models.BudgetUser{{ID: uuid.UUID{9}, Currency: "EUR"}}, nil
}
func (f *fakeBudgets) ListCategories(uuid.UUID) ([]models.SpendingCategory, error) {
	return []models.SpendingCategory{{ID: groceriesID, Key: "groceries", Budget: f.budget}, {ID: feesID, Key: "fees"}}, nil
}
func (f *fakeBudgets) MarkBudgetAlert(_, category uuid.UUID, budget string, threshold int64, month time.Time) (bool, error) {
	key := fmt.Sprint(category, budget, threshold, month)
	first := !f.sent[key]
	f.sent[key] = true
	return first, nil
}

func TestCheckBudgets(t *testing.T) {
	repo := &fakeBudgets{budget: "100", sent: map[string]bool{}}
	defer repositories.ReplaceSpendingGlobals(repo)()
	now := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	var got []int64
	var last BudgetAlertData
	m := NewBankManager(nil, BankConfig{})
	m.Now = func() time.Time { return now }
	m.Notify = func(user uuid.UUID, kind string, data any) {
		assert.Equal(t, uuid.UUID{9}, user)
		assert.Equal(t, models.NotificationAlertBudget, kind)
		last = data.(BudgetAlertData)
		got = append(got, last.Percent)
	}
	// check runs twice (nothing is sent twice) with the total of the month, and returns the percentages notified
	check := func(spent string) []int64 {
		got = nil
		repo.rows = []models.TransactionStatsRow{spendingRow(now.Format(time.DateOnly), models.WITHDRAWAL, spent, "5411")}
		require.NoError(t, m.CheckAllBudgets(context.Background()))
		require.NoError(t, m.CheckAllBudgets(context.Background()))
		return got
	}

	assert.Empty(t, check("79.99"))
	assert.Equal(t, []int64{80}, check("80"))
	assert.Equal(t, BudgetAlertData{CategoryID: groceriesID.String(), Category: "Groceries", CategoryKey: "groceries", Month: "2026-02",
		Spent: "80", Budget: "100", Currency: "EUR", Percent: 80}, last)
	assert.Empty(t, check("99.99"))
	assert.Equal(t, []int64{100}, check("100"))
	assert.Empty(t, check("250"))

	// a new month: one alert when both thresholds are reached at once, none after a refund
	now = now.AddDate(0, 1, 0)
	assert.Equal(t, []int64{120}, check("120"))
	assert.Empty(t, check("90"))

	// a raised budget starts again
	repo.budget = "200"
	assert.Equal(t, []int64{85}, check("170"))
}
