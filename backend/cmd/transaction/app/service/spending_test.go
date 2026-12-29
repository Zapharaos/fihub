package service

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/transaction/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/bankclass"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	groceriesID   = uuid.UUID{1}
	investmentsID = uuid.UUID{2}
	feesID        = uuid.UUID{3}
	salaryID      = uuid.UUID{4}
	testSpending  = []models.SpendingCategory{{ID: groceriesID, Key: "groceries"}, {ID: investmentsID, Key: "investments"}, {ID: feesID, Key: "fees"},
		{ID: salaryID, Key: "salary", Income: true}}
)

// fakeSpending serves rows and the test categories, without rules
type fakeSpending struct {
	repositories.SpendingRepository
	rows     []models.TransactionStatsRow
	from, to time.Time
	checks   []models.SpendingCheck
	choices  map[string]string
}

func (f *fakeSpending) Rows(_ uuid.UUID, from, to time.Time) ([]models.TransactionStatsRow, int64, error) {
	f.from, f.to = from, to
	return f.rows, 1, nil
}
func (f *fakeSpending) ListCategories(uuid.UUID) ([]models.SpendingCategory, error) {
	return testSpending, nil
}
func (f *fakeSpending) ListRules(uuid.UUID) ([]models.SpendingRule, error) { return nil, nil }

func (f *fakeSpending) InvestmentBrokers(uuid.UUID) ([]string, error) { return nil, nil }

func (f *fakeSpending) Checks(uuid.UUID, time.Time, time.Time) ([]models.SpendingCheck, error) {
	return append([]models.SpendingCheck{}, f.checks...), nil
}

func (f *fakeSpending) SaveChecks(_ uuid.UUID, checks []models.SpendingCheck) error {
	f.checks = checks
	return nil
}

func (f *fakeSpending) DeleteChecks(uuid.UUID, time.Time, time.Time) error {
	f.checks = nil
	return nil
}

func (f *fakeSpending) RecurringChoices(uuid.UUID) (map[string]string, error) { return f.choices, nil }

func (f *fakeSpending) SetRecurringChoice(_ uuid.UUID, payee, choice string) error {
	f.choices = map[string]string{}
	if choice != "" {
		f.choices[payee] = choice
	}
	return nil
}

func (f *fakeSpending) FirstYear(uuid.UUID) (int32, error) { return 2025, nil }

func spendingRow(date string, typ models.TransactionType, price, mcc string) models.TransactionStatsRow {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		panic(err)
	}
	return models.TransactionStatsRow{ID: uuid.New(), Date: day, Type: typ, Price: decimal.RequireFromString(price), Currency: "EUR", MCC: mcc}
}

func spendingFixture() []models.TransactionStatsRow {
	return []models.TransactionStatsRow{
		spendingRow("2026-01-31", models.WITHDRAWAL, "10", "5411"),
		spendingRow("2026-02-01", models.WITHDRAWAL, "50.10", "5411"),
		spendingRow("2026-02-10", models.DEPOSIT, "20", "5411"),     // card refund: deducted
		spendingRow("2026-02-11", models.DEPOSIT, "2000", ""),       // income
		spendingRow("2026-02-12", models.WITHDRAWAL, "100", ""),     // without category
		spendingRow("2026-02-13", models.WITHDRAWAL, "500", "6211"), // investment
		spendingRow("2026-02-14", models.TransferOut, "300", ""),    // internal transfer
		spendingRow("2026-02-15", models.BUY, "400", ""),            // investment
		spendingRow("2026-02-28", models.FEE, "3", ""),
	}
}

func TestComputeSpending(t *testing.T) {
	rows := append(spendingFixture(), spendingRow("2026-02-20", models.INTEREST, "5", ""),
		spendingRow("2026-02-21", models.DEPOSIT, "50", "6211"), // back from the investments
		models.TransactionStatsRow{Date: time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC),
			Type: models.WITHDRAWAL, Price: decimal.NewFromInt(7), Currency: "USD"})
	salary, correction := spendingRow("2026-02-25", models.DEPOSIT, "1500", ""), spendingRow("2026-02-26", models.WITHDRAWAL, "100", "")
	salary.CategoryID = uuid.NullUUID{UUID: salaryID, Valid: true}
	correction.CategoryID = salary.CategoryID // too much was paid: deducted from the income, not spending
	rows = append(rows, salary, correction)
	got := ComputeSpending(rows, bankclass.NewCategorizer(testSpending, nil, nil),
		time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), 3, "EUR")

	assert.Equal(t, []string{"2025-12", "2026-01", "2026-02"}, got.Months)
	assert.Equal(t, []string{"0", "10", "133.1"}, got.Totals)
	assert.Equal(t, []string{"0", "0", "3405"}, got.Income)
	assert.Equal(t, []models.SpendingCategoryTotal{
		{Amounts: []string{"0", "0", "2005"}},
		{CategoryID: &salaryID, Amounts: []string{"0", "0", "1400"}},
	}, got.IncomeCategories)
	assert.Equal(t, []string{"0", "0", "450"}, got.Invested)
	assert.Equal(t, []models.SpendingCategoryTotal{
		{Amounts: []string{"0", "0", "100"}},
		{CategoryID: &groceriesID, Amounts: []string{"0", "10", "30.1"}},
		{CategoryID: &feesID, Amounts: []string{"0", "0", "3"}},
	}, got.Categories)
}

func TestGetSpending(t *testing.T) {
	repo := &fakeSpending{rows: spendingFixture()}
	defer repositories.ReplaceSpendingGlobals(repo)()
	user := uuid.NewString()

	response, err := (&Service{}).GetSpending(context.Background(), &transactionpb.GetSpendingRequest{UserId: user, Month: "2026-02", Months: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-01", "2026-02"}, response.GetMonths())
	assert.Equal(t, int32(2025), response.GetFirstYear())
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), repo.from)
	assert.Equal(t, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), repo.to)

	for _, req := range []*transactionpb.GetSpendingRequest{
		{UserId: "x"}, {UserId: user, Month: "2026-13"}, {UserId: user, Months: -1}, {UserId: user, Months: 241},
	} {
		_, err = (&Service{}).GetSpending(context.Background(), req)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), req.String())
	}
}

func TestSetSpendingChecks(t *testing.T) {
	repo := &fakeSpending{rows: spendingFixture()}
	defer repositories.ReplaceSpendingGlobals(repo)()
	user := uuid.NewString()
	set := func(month string, months int32, checked bool) error {
		_, err := (&Service{}).SetSpendingChecks(context.Background(), &transactionpb.SetSpendingChecksRequest{UserId: user, Month: month, Months: months, Checked: checked})
		return err
	}
	changed := func() map[string]bool {
		response, err := (&Service{}).GetSpending(context.Background(), &transactionpb.GetSpendingRequest{UserId: user, Month: "2026-02", Months: 24})
		require.NoError(t, err)
		got := map[string]bool{}
		for _, check := range response.GetChecks() {
			got[check.GetMonth()] = check.GetChanged()
		}
		return got
	}

	require.NoError(t, set("2026-02", 3, true))
	assert.Equal(t, map[string]bool{"2025-12": false, "2026-01": false, "2026-02": false}, changed())
	// a payment of another amount, one chosen in another category, and one in a month without any
	repo.rows[0].Price = decimal.NewFromInt(11)
	assert.Equal(t, map[string]bool{"2025-12": false, "2026-01": true, "2026-02": false}, changed())
	repo.rows[4].CategoryID = uuid.NullUUID{UUID: groceriesID, Valid: true}
	repo.rows = append([]models.TransactionStatsRow{spendingRow("2025-12-31", models.WITHDRAWAL, "1", "")}, repo.rows...)
	assert.Equal(t, map[string]bool{"2025-12": true, "2026-01": true, "2026-02": true}, changed())
	require.NoError(t, set("2026-02", 3, true))
	assert.Equal(t, map[string]bool{"2025-12": false, "2026-01": false, "2026-02": false}, changed())
	require.NoError(t, set("2026-02", 3, false))
	assert.Empty(t, changed())

	// the months to come are left out
	now := monthStart(time.Now())
	require.NoError(t, set(now.AddDate(0, 2, 0).Format(monthLayout), 4, true))
	require.Len(t, repo.checks, 2)
	assert.Equal(t, now.Format(monthLayout), repo.checks[1].Month)
	assert.Equal(t, codes.InvalidArgument, status.Code(set(now.AddDate(0, 2, 0).Format(monthLayout), 1, true)))
	assert.Equal(t, codes.InvalidArgument, status.Code(set("x", 1, true)))
}

func TestListSpendingPayments(t *testing.T) {
	repo := &fakeSpending{rows: spendingFixture()[1:]}
	defer repositories.ReplaceSpendingGlobals(repo)()
	response, err := (&Service{}).ListSpendingPayments(context.Background(), &transactionpb.ListSpendingPaymentsRequest{UserId: uuid.NewString(), Month: "2026-02", Currency: "EUR"})
	require.NoError(t, err)

	type line struct {
		amount  string
		counted bool
	}
	var got []line
	for _, p := range response.GetPayments() {
		got = append(got, line{p.GetAmount(), p.GetCounted()})
		assert.Equal(t, p.GetAmount(), p.GetConverted())
	}
	// the latest first, without the transfer and the purchase of securities
	assert.Equal(t, []line{{"3", true}, {"500", false}, {"100", true}, {"-2000", false}, {"-20", true}, {"50.1", true}}, got)
	assert.Equal(t, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), repo.from)

	// a whole year
	_, err = (&Service{}).ListSpendingPayments(context.Background(), &transactionpb.ListSpendingPaymentsRequest{UserId: uuid.NewString(), Month: "2025-12", Months: 12})
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), repo.from)
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), repo.to)
	_, err = (&Service{}).ListSpendingPayments(context.Background(), &transactionpb.ListSpendingPaymentsRequest{UserId: uuid.NewString(), Months: 241})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// fakeTransactions records the filter of the list, and serves items
type fakeTransactions struct {
	repositories.Repository
	filter models.TransactionFilter
	items  []models.Transaction
}

func (f *fakeTransactions) List(filter models.TransactionFilter) ([]models.Transaction, int64, error) {
	f.filter = filter
	return f.items, int64(len(f.items)), nil
}

func TestListTransactionsByCategory(t *testing.T) {
	rows := spendingFixture()
	defer repositories.ReplaceSpendingGlobals(&fakeSpending{rows: rows})()
	list := &fakeTransactions{}
	defer repositories.ReplaceGlobals(list)()

	tests := []struct {
		name       string
		categories []string
		want       []uuid.UUID
	}{
		{"no filter", nil, nil},
		{"without category: neither the income, nor the transfers and investments", []string{"none"}, []uuid.UUID{rows[4].ID}},
		{"a category, its refund included", []string{groceriesID.String()}, []uuid.UUID{rows[0].ID, rows[1].ID, rows[2].ID}},
		{"several", []string{"none", feesID.String()}, []uuid.UUID{rows[4].ID, rows[8].ID}},
		{"nothing matches: an empty list, not every transaction", []string{uuid.NewString()}, []uuid.UUID{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Service{}).ListTransactions(context.Background(), &transactionpb.ListTransactionsRequest{UserId: uuid.NewString(), SpendingCategoryIds: tt.categories})
			require.NoError(t, err)
			assert.Equal(t, tt.want, list.filter.IDs)
		})
	}

	_, err := (&Service{}).ListTransactions(context.Background(), &transactionpb.ListTransactionsRequest{UserId: uuid.NewString(), SpendingCategoryIds: []string{"x"}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestListTransactionsCategories(t *testing.T) {
	rows := spendingFixture()
	spending := &fakeSpending{rows: rows}
	defer repositories.ReplaceSpendingGlobals(spending)()
	list := &fakeTransactions{}
	defer repositories.ReplaceGlobals(list)()
	bank := models.AccountSummary{Type: models.AccountTypeBank}
	categories := func() []string {
		response, err := (&Service{}).ListTransactions(context.Background(), &transactionpb.ListTransactionsRequest{UserId: uuid.NewString()})
		require.NoError(t, err)
		var got []string
		for _, item := range response.GetTransactions() {
			got = append(got, item.GetSpendingCategoryId())
		}
		return got
	}

	// no bank account: nothing more is loaded
	list.items = []models.Transaction{{ID: rows[1].ID, Date: rows[1].Date}}
	assert.Equal(t, []string{""}, categories())
	assert.True(t, spending.to.IsZero())

	// a payment, one without category, an income and a transfer
	list.items = nil
	for _, i := range []int{6, 4, 3, 1} {
		list.items = append(list.items, models.Transaction{ID: rows[i].ID, Date: rows[i].Date, Account: bank})
	}
	assert.Equal(t, []string{"", "", "", groceriesID.String()}, categories())
	assert.Equal(t, rows[1].Date, spending.from)
	assert.True(t, spending.to.After(rows[6].Date))
}

// TestSetSpendingBudgetsMonths: a budget starts in a month which started, listed once (the fake refuses any stored one)
func TestSetSpendingBudgetsMonths(t *testing.T) {
	for _, month := range []string{"2026-13", "1969-12", "2026-01", time.Now().AddDate(0, 2, 0).Format("2006-01")} {
		_, err := (&Service{}).SetSpendingBudgets(context.Background(), &transactionpb.SetSpendingBudgetsRequest{UserId: uuid.NewString(), Id: uuid.NewString(),
			Budgets: []*transactionpb.SpendingBudget{{Month: "2026-01", Amount: "5"}, {Month: month, Amount: "6"}}})
		assert.Equal(t, codes.InvalidArgument, status.Code(err), month)
	}
}
