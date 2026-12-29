package repositories

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresIntegrationSpending runs against a migrated database (FIHUB_TEST_POSTGRES_DSN)
func TestPostgresIntegrationSpending(t *testing.T) {
	dsn := os.Getenv("FIHUB_TEST_POSTGRES_DSN")
	if dsn == "" || testing.Short() {
		t.Skip("FIHUB_TEST_POSTGRES_DSN not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewPostgresSpendingRepository(db)

	newUser := func() uuid.UUID {
		id := uuid.New()
		_, err := db.Exec(`INSERT INTO users (id, email, password, updated_at) VALUES ($1, $2, 'x', NOW())`, id, id.String()+"@test")
		require.NoError(t, err)
		return id
	}
	owner, intruder := newUser(), newUser()
	brokerID := uuid.New()
	_, err = db.Exec(`INSERT INTO brokers (id, name, disabled) VALUES ($1, $2, false)`, brokerID, "Bank "+brokerID.String()[:8])
	require.NoError(t, err)
	accountID, err := NewPostgresAccountRepository(db).Create(owner, models.AccountInput{BrokerID: brokerID, Name: "Current", Type: models.AccountTypeBank, Currency: "EUR"})
	require.NoError(t, err)
	day := time.Date(2026, 2, 28, 23, 0, 0, 0, time.UTC)
	paymentID, err := NewPostgresRepository(db).Create(models.TransactionInput{UserID: owner, BrokerID: brokerID, AccountID: accountID,
		Date: day, Type: models.WITHDRAWAL, Quantity: decimal.NewFromInt(12), Price: decimal.NewFromInt(12), Currency: "EUR", FeeCurrency: "EUR", Source: models.SourceManual})
	require.NoError(t, err)

	year, err := repo.FirstYear(owner)
	require.NoError(t, err)
	assert.Equal(t, int32(2026), year)
	year, err = repo.FirstYear(intruder)
	require.NoError(t, err)
	assert.Zero(t, year)

	// checked months
	january, march := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, repo.SaveChecks(owner, []models.SpendingCheck{{Month: "2026-01"}, {Month: "2026-02", Fingerprint: "a"}, {Month: "2026-03"}}))
	require.NoError(t, repo.SaveChecks(owner, []models.SpendingCheck{{Month: "2026-02", Fingerprint: "b"}}))
	require.NoError(t, repo.DeleteChecks(intruder, january, march))
	checks, err := repo.Checks(owner, january, march)
	require.NoError(t, err)
	require.Len(t, checks, 2)
	assert.Equal(t, "2026-01", checks[0].Month)
	assert.Equal(t, "b", checks[1].Fingerprint)
	assert.WithinDuration(t, time.Now(), checks[1].CheckedAt, time.Minute)
	require.NoError(t, repo.DeleteChecks(owner, january, march))
	checks, err = repo.Checks(owner, january, march.AddDate(0, 1, 0))
	require.NoError(t, err)
	assert.Len(t, checks, 1)

	// recurring payees
	require.NoError(t, repo.SetRecurringChoice(owner, "gym", "auto"))
	require.NoError(t, repo.SetRecurringChoice(owner, "gym", "none"))
	require.NoError(t, repo.SetRecurringChoice(owner, "baker", "12m"))
	require.NoError(t, repo.SetRecurringChoice(intruder, "baker", ""))
	choices, err := repo.RecurringChoices(owner)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"gym": "none", "baker": "12m"}, choices)
	require.NoError(t, repo.SetRecurringChoice(owner, "baker", ""))
	choices, err = repo.RecurringChoices(owner)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"gym": "none"}, choices)

	// a new user has the default categories
	categories, err := repo.ListCategories(owner)
	require.NoError(t, err)
	assert.Len(t, categories, 20)
	income := slices.DeleteFunc(slices.Clone(categories), func(c models.SpendingCategory) bool { return !c.Income })
	assert.Len(t, income, 5)
	_, err = repo.SetBudgets(owner, income[0].ID, nil)
	assert.ErrorIs(t, err, models.ErrSpendingCategoryNotFound) // no budget for the income
	bonus, err := repo.CreateCategory(owner, "Bonus", "", true)
	require.NoError(t, err)
	assert.True(t, bonus.Income)

	pets, err := repo.CreateCategory(owner, "Pets", "🐾", false)
	require.NoError(t, err)
	_, err = repo.CreateCategory(owner, "PETS", "", true)
	assert.ErrorIs(t, err, models.ErrSpendingCategoryExists)
	renamed, err := repo.UpdateCategory(owner, categories[0].ID, "Mine", "🏡")
	require.NoError(t, err)
	assert.Equal(t, models.SpendingCategory{ID: categories[0].ID, Key: categories[0].Key, Name: "Mine", Icon: "🏡", Income: categories[0].Income}, renamed)
	reset, err := repo.UpdateCategory(owner, categories[0].ID, "", "")
	require.NoError(t, err)
	assert.Equal(t, categories[0], reset)
	_, err = repo.UpdateCategory(owner, pets.ID, "", "🐾")
	assert.ErrorIs(t, err, models.ErrSpendingNameInvalid)

	// budgets, and their alerts sent once
	amount := decimal.NewNullDecimal(decimal.RequireFromString("250.50"))
	now := time.Now().UTC()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	_, err = repo.SetBudgets(intruder, pets.ID, map[time.Time]decimal.NullDecimal{thisMonth: amount})
	assert.ErrorIs(t, err, models.ErrSpendingCategoryNotFound)
	budgetUsers := func() int {
		users, err := repo.BudgetUsers(uuid.NullUUID{UUID: owner, Valid: true})
		require.NoError(t, err)
		return len(users)
	}
	assert.Zero(t, budgetUsers())
	budgeted, err := repo.SetBudgets(owner, pets.ID, map[time.Time]decimal.NullDecimal{thisMonth: amount})
	require.NoError(t, err)
	assert.Equal(t, "250.5", budgeted.Budget)
	users, err := repo.BudgetUsers(uuid.NullUUID{})
	require.NoError(t, err)
	assert.Contains(t, users, models.BudgetUser{ID: owner, Currency: "EUR"})
	_, err = db.Exec(`UPDATE users SET alert_budget = false WHERE id = $1`, owner)
	require.NoError(t, err)
	assert.Zero(t, budgetUsers())
	month := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, want := range []bool{true, false} {
		first, err := repo.MarkBudgetAlert(owner, pets.ID, "250.5", 80, month)
		require.NoError(t, err)
		assert.Equal(t, want, first)
	}
	first, err := repo.MarkBudgetAlert(owner, pets.ID, "250.5", 80, month.AddDate(0, 1, 0))
	require.NoError(t, err)
	assert.True(t, first)
	// the history is replaced; a budget which changes nothing leaves it
	set := func(budgets map[time.Time]decimal.NullDecimal) (current string, history []models.SpendingBudget) {
		category, err := repo.SetBudgets(owner, pets.ID, budgets)
		require.NoError(t, err)
		list, err := repo.ListCategories(owner)
		require.NoError(t, err)
		for _, c := range list {
			if c.ID == pets.ID {
				assert.Equal(t, category.Budget, c.Budget)
				history = c.Budgets
			}
		}
		return category.Budget, history
	}
	hundred, first2020 := decimal.NewNullDecimal(decimal.NewFromInt(100)), time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	old, current := models.SpendingBudget{Month: "2020-01", Amount: "100"}, models.SpendingBudget{Month: thisMonth.Format("2006-01"), Amount: "250.5"}
	budget, history := set(map[time.Time]decimal.NullDecimal{first2020: hundred, first2020.AddDate(0, 1, 0): hundred, thisMonth: amount})
	assert.Equal(t, "250.5", budget)
	assert.Equal(t, []models.SpendingBudget{old, current}, history)
	budget, history = set(map[time.Time]decimal.NullDecimal{first2020: hundred, thisMonth: {}})
	assert.Empty(t, budget)
	assert.Equal(t, []models.SpendingBudget{old, {Month: current.Month}}, history)
	budget, history = set(map[time.Time]decimal.NullDecimal{first2020: {}, thisMonth: hundred})
	assert.Equal(t, "100", budget)
	assert.Equal(t, []models.SpendingBudget{{Month: current.Month, Amount: "100"}}, history)
	budget, history = set(nil)
	assert.Empty(t, budget)
	assert.Empty(t, history)

	rule, err := repo.CreateRule(owner, "vet", pets.ID)
	require.NoError(t, err)
	_, err = repo.CreateRule(owner, "VET", pets.ID)
	assert.ErrorIs(t, err, models.ErrSpendingRuleExists)
	other, err := repo.CreateRule(owner, "clinic", pets.ID)
	require.NoError(t, err)
	_, err = repo.UpdateRule(owner, other.ID, "Vet", pets.ID)
	assert.ErrorIs(t, err, models.ErrSpendingRuleExists)
	updated, err := repo.UpdateRule(owner, rule.ID, "VET", categories[0].ID)
	require.NoError(t, err)
	assert.Equal(t, models.SpendingRule{ID: rule.ID, Pattern: "VET", CategoryID: categories[0].ID}, updated)

	// IDOR: nothing of another user can be used nor changed
	_, err = repo.UpdateCategory(intruder, pets.ID, "x", "")
	assert.ErrorIs(t, err, models.ErrSpendingCategoryNotFound)
	assert.ErrorIs(t, repo.DeleteCategory(intruder, pets.ID), models.ErrSpendingCategoryNotFound)
	_, err = repo.CreateRule(intruder, "x", pets.ID)
	assert.ErrorIs(t, err, models.ErrSpendingCategoryNotFound)
	assert.ErrorIs(t, repo.DeleteRule(intruder, rule.ID), models.ErrSpendingRuleNotFound)
	others, err := repo.ListCategories(intruder)
	require.NoError(t, err)
	_, err = repo.UpdateRule(intruder, rule.ID, "x", others[0].ID)
	assert.ErrorIs(t, err, models.ErrSpendingRuleNotFound)
	_, err = repo.UpdateRule(owner, rule.ID, "x", others[0].ID)
	assert.ErrorIs(t, err, models.ErrSpendingRuleNotFound)
	assert.ErrorIs(t, repo.SetPaymentCategory(intruder, paymentID, others[0].ID), models.ErrSpendingCategoryNotFound)
	assert.ErrorIs(t, repo.SetPaymentCategory(owner, paymentID, others[0].ID), models.ErrSpendingCategoryNotFound)

	chosen := func() uuid.NullUUID {
		rows, accounts, err := repo.Rows(owner, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.Equal(t, int64(1), accounts)
		require.Len(t, rows, 1)
		assert.Equal(t, paymentID, rows[0].ID)
		assert.Equal(t, accountID, rows[0].AccountID)
		return rows[0].CategoryID
	}
	assert.False(t, chosen().Valid)
	require.NoError(t, repo.SetPaymentCategory(owner, paymentID, categories[0].ID))
	require.NoError(t, repo.SetPaymentCategory(owner, paymentID, pets.ID))
	require.NoError(t, repo.SetPaymentCategory(intruder, paymentID, uuid.Nil))
	assert.Equal(t, pets.ID, chosen().UUID)
	byPayment, err := repo.PaymentCategories(owner)
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID]uuid.UUID{paymentID: pets.ID}, byPayment)
	byPayment, err = repo.PaymentCategories(intruder)
	require.NoError(t, err)
	assert.Empty(t, byPayment)
	require.NoError(t, repo.SetPaymentCategory(owner, paymentID, uuid.Nil))
	assert.False(t, chosen().Valid)

	// only the brokers without a bank account
	investBroker := uuid.New()
	investName := "Invest " + investBroker.String()[:8]
	_, err = db.Exec(`INSERT INTO brokers (id, name, disabled) VALUES ($1, $2, false)`, investBroker, investName)
	require.NoError(t, err)
	for name, broker := range map[string]uuid.UUID{"PEA": investBroker, "CTO": brokerID} {
		_, err = NewPostgresAccountRepository(db).Create(owner, models.AccountInput{BrokerID: broker, Name: name, Type: models.AccountTypeCTO, Currency: "EUR"})
		require.NoError(t, err)
	}
	brokers, err := repo.InvestmentBrokers(owner)
	require.NoError(t, err)
	assert.Equal(t, []string{investName}, brokers)
	brokers, err = repo.InvestmentBrokers(intruder)
	require.NoError(t, err)
	assert.Empty(t, brokers)

	// the investments cannot be deleted
	owned, err := repo.ListCategories(owner)
	require.NoError(t, err)
	investments := slices.IndexFunc(owned, func(c models.SpendingCategory) bool { return c.Key == models.SpendingInvestmentsKey })
	require.GreaterOrEqual(t, investments, 0)
	assert.ErrorIs(t, repo.DeleteCategory(owner, owned[investments].ID), models.ErrSpendingCategoryInvalid)

	// a deleted category takes its rules and choices with it
	require.NoError(t, repo.SetPaymentCategory(owner, paymentID, pets.ID))
	require.NoError(t, repo.DeleteCategory(owner, pets.ID))
	assert.False(t, chosen().Valid)
	rules, err := repo.ListRules(owner)
	require.NoError(t, err)
	assert.Equal(t, []models.SpendingRule{updated}, rules)
}
