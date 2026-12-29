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

// analyse runs the analysis on "date payee amount mcc" payments, sorted by date
func analyse(t *testing.T, now string, choices map[string]string, budget string, payments ...[4]string) models.SpendingAnalysis {
	t.Helper()
	var rows []models.TransactionStatsRow
	original := map[uuid.UUID]decimal.Decimal{}
	for _, p := range payments {
		row := spendingRow(p[0], models.WITHDRAWAL, p[2], p[3])
		row.Counterparty = p[1]
		original[row.ID] = row.Price
		rows = append(rows, row)
	}
	day, err := time.Parse(time.DateOnly, now)
	require.NoError(t, err)
	categories := []models.SpendingCategory{{ID: groceriesID, Key: "groceries", Budget: budget}}
	return ComputeSpendingAnalysis(rows, original, bankclass.NewCategorizer(categories, nil, nil), categories, choices, "EUR", day.Add(10*time.Hour))
}

func TestRecurringPayments(t *testing.T) {
	gym := [][4]string{{"2026-07-31", "City Gym 0731", "30", ""}, {"2026-08-31", "CITY GYM 0831", "30", ""}, {"2026-10-01", "City Gym 1001", "30", ""}, {"2026-10-30", "City Gym 1030", "33", ""}}
	one := func(now string, choices map[string]string, payments ...[4]string) *models.RecurringPayment {
		got := analyse(t, now, choices, "", payments...)
		if len(got.Recurring) == 0 {
			return nil
		}
		require.Len(t, got.Recurring, 1)
		return &got.Recurring[0]
	}

	got := one("2026-11-10", nil, gym...)
	require.NotNil(t, got)
	assert.Equal(t, "city gym", got.Payee)
	assert.Equal(t, "City Gym 1030", got.Name)
	assert.Equal(t, "1m", got.Period)
	assert.Equal(t, []string{"33", "30", "2026-10-30", "2026-11-30", models.RecurringActive},
		[]string{got.Amount, got.PreviousAmount, got.LastDate, got.NextDate, got.State})
	assert.Equal(t, models.RecurringLate, one("2026-12-05", nil, gym...).State)
	assert.Equal(t, models.RecurringStopped, one("2026-12-20", nil, gym...).State)
	assert.Nil(t, one("2027-04-01", nil, gym...), "stopped long ago")
	assert.Equal(t, models.RecurringNew, one("2026-11-10", nil, append([][4]string{{"2026-01-01", "Shop", "5", ""}}, gym...)...).State)

	// what the user said wins
	assert.Nil(t, one("2026-11-10", map[string]string{"city gym": "none"}, gym...))
	picked := one("2026-11-10", map[string]string{"baker": "auto"}, [4]string{"2026-10-02", "Baker", "3", ""}, [4]string{"2026-10-20", "Baker", "4", ""}, [4]string{"2026-11-03", "Baker", "2", ""})
	require.NotNil(t, picked)
	assert.True(t, picked.Manual)
	assert.Equal(t, "1m", picked.Period)
	assert.Equal(t, "7", picked.Amount, "the month before: this one is not over")

	// a subscription next to purchases, a yearly bill, a bill which varies
	mixed := one("2026-11-10", nil, [4]string{"2026-08-05", "Store", "7", ""}, [4]string{"2026-08-20", "Store", "54", ""}, [4]string{"2026-09-05", "Store", "7", ""},
		[4]string{"2026-09-07", "Store", "12", ""}, [4]string{"2026-10-05", "Store", "7", ""}, [4]string{"2026-11-05", "Store", "7", ""})
	require.NotNil(t, mixed)
	assert.Equal(t, "7", mixed.Amount)
	assert.Equal(t, "12m", one("2026-11-10", nil, [4]string{"2025-10-02", "Insurer", "300", ""}, [4]string{"2026-10-05", "Insurer", "310", ""}).Period)
	energy := one("2026-07-01", nil, [4]string{"2026-01-10", "Power", "120", ""}, [4]string{"2026-02-10", "Power", "110", ""}, [4]string{"2026-03-10", "Power", "95", ""},
		[4]string{"2026-04-10", "Power", "80", ""}, [4]string{"2026-05-10", "Power", "70", ""}, [4]string{"2026-06-10", "Power", "65", ""})
	require.NotNil(t, energy)
	assert.Empty(t, energy.PreviousAmount)

	// a lesson every week, and the period picked by the user
	var lessons [][4]string
	for day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC); day.Before(time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)); day = day.AddDate(0, 0, 7) {
		lessons = append(lessons, [4]string{day.Format(time.DateOnly), "Lessons", "20", ""})
	}
	lesson := one("2026-11-04", nil, lessons...)
	require.NotNil(t, lesson)
	assert.Equal(t, []string{"1w", "2026-11-10"}, []string{lesson.Period, lesson.NextDate})
	assert.Equal(t, "1w", one("2026-11-04", map[string]string{"lessons": "auto"}, lessons...).Period)
	assert.Equal(t, models.RecurringStopped, one("2026-11-15", nil, lessons...).State)
	// 10, 17 and 24 November
	assert.Equal(t, "60", analyse(t, "2026-11-04", nil, "", lessons...).Forecast.Recurring)
	quarterly := one("2026-11-10", map[string]string{"city gym": "3m"}, gym...)
	assert.Equal(t, []string{"3m", "2027-01-30"}, []string{quarterly.Period, quarterly.NextDate})
	assert.True(t, quarterly.Manual)

	// weekly groceries, and two purchases a year apart, are no subscription
	var weekly [][4]string
	for day, i := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), 0; i < 14; day, i = day.AddDate(0, 0, 7), i+1 {
		weekly = append(weekly, [4]string{day.Format(time.DateOnly), "Market", decimal.NewFromInt(int64(40 + i*7%23)).String(), "5411"})
	}
	assert.Nil(t, one("2026-11-10", nil, weekly...))
	assert.Nil(t, one("2026-11-10", nil, [4]string{"2025-10-02", "Hotel", "300", ""}, [4]string{"2026-10-05", "Hotel", "90", ""}))
}

func TestForecastMonth(t *testing.T) {
	payments := [][4]string{
		{"2026-07-20", "Market", "999", "5411"}, // incomplete first month: left out
		{"2026-08-28", "Landlord", "800", ""}, {"2026-08-10", "Market", "310", "5411"},
		{"2026-09-10", "Market", "290", "5411"}, {"2026-09-28", "Landlord", "800", ""},
		{"2026-10-10", "Market", "330", "5411"}, {"2026-10-28", "Landlord", "800", ""},
		{"2026-11-02", "Market", "150", "5411"},
	}
	payments[1], payments[2] = payments[2], payments[1]
	got := analyse(t, "2026-11-10", map[string]string{"market": "none"}, "200", payments...).Forecast
	require.NotNil(t, got)
	assert.Equal(t, int32(3), got.Months)
	assert.Equal(t, int32(20), got.DaysLeft)
	// (310 + 290 + 330) / 3 = 310 per month, i.e. 206.67 for 20 days out of 30
	assert.Equal(t, []string{"150", "800", "206.67", "1156.67", "1110"}, []string{got.Spent, got.Recurring, got.Usual, got.Total, got.Average})
	// 50 left at 10.33 per day: exceeded on the fifth day
	assert.Equal(t, []models.SpendingBudgetForecast{{CategoryID: groceriesID, Budget: "200", Spent: "150", Total: "356.67", OverOn: "2026-11-15"}}, got.Budgets)

	over := analyse(t, "2026-11-10", map[string]string{"market": "none"}, "100", payments...).Forecast
	assert.Empty(t, over.Budgets[0].OverOn, "already over")
	assert.Equal(t, "800", analyse(t, "2026-11-30", nil, "", payments...).Forecast.Recurring, "late, on the last day")
	assert.Equal(t, "0", analyse(t, "2026-12-15", nil, "", payments...).Forecast.Spent)
	assert.Nil(t, analyse(t, "2026-11-10", nil, "", payments[7]).Forecast, "no earlier month")
	assert.Nil(t, analyse(t, "2026-11-10", nil, "").Forecast)
}

// a payee paid several times a month: what is not paid yet this month is still expected
func TestForecastSeveralPaymentsAMonth(t *testing.T) {
	payments := [][4]string{{"2026-01-10", "Market", "100", "5411"}, {"2026-01-17", "Market", "100", "5411"}, {"2026-01-24", "Market", "100", "5411"},
		{"2026-02-10", "Market", "100", "5411"}, {"2026-02-17", "Market", "100", "5411"}, {"2026-02-24", "Market", "100", "5411"},
		{"2026-03-10", "Market", "100", "5411"}}
	choices := map[string]string{"market": "1m"}
	got := analyse(t, "2026-03-12", choices, "250", payments...)
	require.Len(t, got.Recurring, 1)
	assert.Equal(t, []string{"300", "2026-03-31", models.RecurringActive}, []string{got.Recurring[0].Amount, got.Recurring[0].NextDate, got.Recurring[0].State})
	assert.Equal(t, []string{"100", "200", "0", "300"}, []string{got.Forecast.Spent, got.Forecast.Recurring, got.Forecast.Usual, got.Forecast.Total})
	assert.Equal(t, "300", got.Forecast.Budgets[0].Total)

	// the month is over, or more is already paid: nothing left to expect
	assert.Equal(t, "0", analyse(t, "2026-03-31", choices, "", payments...).Forecast.Recurring)
	paid := append(payments, [4]string{"2026-03-11", "Market", "250", "5411"})
	got = analyse(t, "2026-03-12", choices, "", paid...)
	assert.Equal(t, []string{"0", "350"}, []string{got.Forecast.Recurring, got.Forecast.Total})
	assert.Equal(t, "2026-04-10", got.Recurring[0].NextDate)
}

func TestSetRecurringPayee(t *testing.T) {
	repo := &fakeSpending{rows: spendingFixture()}
	defer repositories.ReplaceSpendingGlobals(repo)()
	user := uuid.NewString()
	set := func(payee, choice string) error {
		_, err := (&Service{}).SetRecurringPayee(context.Background(), &transactionpb.SetRecurringPayeeRequest{UserId: user, Payee: payee, Choice: choice})
		return err
	}
	require.NoError(t, set("Café  N°12", "3m"))
	assert.Equal(t, map[string]string{"cafe n": "3m"}, repo.choices)
	response, err := (&Service{}).GetSpendingAnalysis(context.Background(), &transactionpb.GetSpendingAnalysisRequest{UserId: user, Currency: "EUR"})
	require.NoError(t, err)
	assert.Equal(t, repo.choices, response.GetChoices())
	require.NoError(t, set("cafe n", ""))
	assert.Empty(t, repo.choices)
	assert.Equal(t, codes.InvalidArgument, status.Code(set(" - ", "auto")))
	assert.Equal(t, codes.InvalidArgument, status.Code(set("cafe", "5m")))
}
