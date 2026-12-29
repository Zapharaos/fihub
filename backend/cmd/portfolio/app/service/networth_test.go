package service

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/fx"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
)

// fakeEstate is a PropertiesRepository of a single user
type fakeEstate struct {
	repositories.PropertiesRepository
	properties []models.Property
	loans      []models.Loan
}

func (f *fakeEstate) ListProperties(context.Context, uuid.UUID) ([]models.Property, error) {
	return f.properties, nil
}
func (f *fakeEstate) ListLoans(context.Context, uuid.UUID) ([]models.Loan, error) {
	return f.loans, nil
}
func (f *fakeEstate) SaveProperty(_ context.Context, _ uuid.UUID, p models.Property) (uuid.UUID, error) {
	if p.ID != uuid.Nil {
		return uuid.Nil, models.ErrPropertyNotFound
	}
	p.ID = uuid.New()
	f.properties = append(f.properties, p)
	return p.ID, nil
}
func (f *fakeEstate) SaveLoan(_ context.Context, _ uuid.UUID, l models.Loan) (uuid.UUID, error) {
	l.ID = uuid.New()
	f.loans = append(f.loans, l)
	return l.ID, nil
}

type fakeRates map[string]decimal.Decimal

func (f fakeRates) Rates(context.Context, string, string, []time.Time) (map[string]decimal.Decimal, error) {
	return f, nil
}

func flat(currency, purchased string) *portfoliopb.Property {
	return &portfoliopb.Property{Name: "Flat", Currency: currency, PurchasedOn: purchased, PurchasePrice: "100000", Fees: "8000", Share: "50",
		Valuations: []*portfoliopb.PropertyValuation{{Date: "2024-01-05", Value: "120000"}}}
}

func TestNetWorth(t *testing.T) {
	_, svc, _ := setup(t)
	t.Cleanup(repositories.ReplacePropertiesGlobals(&fakeEstate{}))

	// nothing but the accounts
	r, err := svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.False(t, r.GetHasProperty())
	require.Len(t, r.GetPoints(), 10)
	accounts := map[string]string{}
	for _, p := range r.GetPoints() {
		accounts[p.GetDate()] = p.GetFinancial()
		assert.Equal(t, p.GetFinancial(), p.GetNetWorth())
	}

	property, err := svc.SaveProperty(ctx(), &portfoliopb.SavePropertyRequest{UserId: user.String(), Property: flat("EUR", "2023-12-31")})
	require.NoError(t, err)
	id := property.GetId()
	_, err = svc.SaveLoan(ctx(), &portfoliopb.SaveLoanRequest{UserId: user.String(), Loan: &portfoliopb.Loan{PropertyId: &id, Name: "Mortgage", Currency: "EUR",
		Amount: "120000", Rate: "0", StartedOn: "2023-12-08", Months: 12, Insurance: "0", Share: "50"}})
	require.NoError(t, err)

	r, err = svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.True(t, r.GetHasProperty())
	first, last := r.GetPoints()[0], r.GetPoints()[len(r.GetPoints())-1]
	assert.Equal(t, []string{"2023-12-08", "0", "0", "60000", "-60000"},
		[]string{first.GetDate(), first.GetFinancial(), first.GetProperty(), first.GetDebt(), first.GetNetWorth()}, "starts with the loan")
	assert.Equal(t, []string{"2024-01-10", accounts["2024-01-10"], "60000", "55000"},
		[]string{last.GetDate(), last.GetFinancial(), last.GetProperty(), last.GetDebt()})
	assert.Equal(t, dec(accounts["2024-01-10"]).Add(dec("5000")).String(), last.GetNetWorth())

	// the bounds and the granularity
	r, err = svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String(), From: "2023-12-31", To: "2024-01-04", Granularity: "month"})
	require.NoError(t, err)
	require.Len(t, r.GetPoints(), 2)
	assert.Equal(t, "50000", r.GetPoints()[1].GetProperty(), "the purchase price until the first valuation")
	r, err = svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String(), From: "2030-01-01"})
	require.NoError(t, err)
	assert.Empty(t, r.GetPoints())
	_, err = svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String(), Granularity: "hour"})
	assertCode(t, err, codes.InvalidArgument, "granularity-invalid")

	list, err := svc.GetProperties(ctx(), &portfoliopb.GetPropertiesRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.Equal(t, []string{"60000", "55000", "5000"},
		[]string{list.GetProperties()[0].GetValue(), list.GetProperties()[0].GetDebt(), list.GetProperties()[0].GetEquity()})
	assert.Equal(t, []string{"55000", "10000", "2024-12-08"},
		[]string{list.GetLoans()[0].GetRemaining(), list.GetLoans()[0].GetMonthlyPayment(), list.GetLoans()[0].GetEndsOn()})

	// the performance and the value of the portfolio leave them out
	positions, err := svc.GetValueSeries(ctx(), &portfoliopb.GetValueSeriesRequest{UserId: user.String()})
	require.NoError(t, err)
	points := positions.GetSeries()[0].GetPoints()
	assert.Equal(t, accounts["2024-01-10"], points[len(points)-1].GetValue())
}

// TestNetWorthWithoutAccounts: no snapshot at all, a foreign currency
func TestNetWorthWithoutAccounts(t *testing.T) {
	t.Cleanup(repositories.ReplaceGlobals(repositories.NewMemory()))
	t.Cleanup(repositories.ReplacePropertiesGlobals(&fakeEstate{}))
	rates := fakeRates{}
	svc := &Service{Now: func() time.Time { return day(10) }, FX: func() fx.Service { return rates }}
	r, err := svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.Empty(t, r.GetPoints())

	_, err = svc.SaveProperty(ctx(), &portfoliopb.SavePropertyRequest{UserId: user.String(), Property: flat("usd", "2024-01-02")})
	require.NoError(t, err)
	_, err = svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String()})
	assertCode(t, err, codes.Unavailable, "exchange-rate-unavailable")
	list, err := svc.GetProperties(ctx(), &portfoliopb.GetPropertiesRequest{UserId: user.String()})
	require.NoError(t, err, "still editable")
	assert.Equal(t, "Flat", list.GetProperties()[0].GetProperty().GetName())
	assert.Empty(t, list.GetProperties()[0].GetValue())

	rates["2024-01-04"], rates["2024-01-10"] = dec("0.5"), dec("0.8")
	r, err = svc.GetNetWorth(ctx(), &portfoliopb.GetNetWorthRequest{UserId: user.String()})
	require.NoError(t, err)
	require.Len(t, r.GetPoints(), 9)
	assert.Equal(t, "25000", r.GetPoints()[0].GetNetWorth(), "the first rate known")
	assert.Equal(t, "48000", r.GetPoints()[8].GetNetWorth())
}

func TestSavePropertyErrors(t *testing.T) {
	t.Cleanup(repositories.ReplacePropertiesGlobals(&fakeEstate{}))
	svc := &Service{Now: func() time.Time { return day(10) }}
	save := func(change func(p *portfoliopb.Property)) error {
		p := flat("EUR", "2024-01-02")
		change(p)
		_, err := svc.SaveProperty(ctx(), &portfoliopb.SavePropertyRequest{UserId: user.String(), Property: p})
		return err
	}
	assertCode(t, save(func(p *portfoliopb.Property) { p.Currency = "BTC" }), codes.InvalidArgument, "property-currency-invalid")
	assertCode(t, save(func(p *portfoliopb.Property) { p.PurchasePrice = "" }), codes.InvalidArgument, "property-amount-invalid")
	assertCode(t, save(func(p *portfoliopb.Property) { p.Name = "" }), codes.InvalidArgument, "property-name-invalid")
	assertCode(t, save(func(p *portfoliopb.Property) { p.Id = uuid.NewString() }), codes.NotFound, "property-not-found")
	_, err := svc.SaveLoan(ctx(), &portfoliopb.SaveLoanRequest{UserId: user.String(), Loan: &portfoliopb.Loan{Name: "Loan", Currency: "EUR", Amount: "1000",
		Rate: "1", StartedOn: "2024-01-01", Insurance: "0", Share: "100"}})
	assertCode(t, err, codes.InvalidArgument, "loan-months-invalid")
	_, err = svc.SaveLoan(ctx(), &portfoliopb.SaveLoanRequest{UserId: user.String(), Loan: &portfoliopb.Loan{Name: "Loan", Currency: "EUR", Amount: "1000",
		Rate: "1", StartedOn: "2024-01-01", Months: 12, Insurance: "0", Share: "100", Changes: []*portfoliopb.LoanChange{{Date: "2024-01-05", Repaid: "1001"}}}})
	assertCode(t, err, codes.InvalidArgument, "loan-change-invalid")
}
