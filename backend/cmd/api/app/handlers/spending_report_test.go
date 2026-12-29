package handlers_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestExportSpendingReport: the period next to the ones before it, its budgets, and no markup coming from the bank
func TestExportSpendingReport(t *testing.T) {
	tc := setUserClients(gomock.NewController(t), uuid.New().String(), uuid.Nil)
	groceries, leisure, investments, salary := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	tc.EXPECT().ListSpendingCategories(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingCategoriesResponse{Categories: []*transactionpb.SpendingCategory{
		{Id: groceries, Name: "Food & co", Budgets: []*transactionpb.SpendingBudget{{Month: "2025-01", Amount: "50"}, {Month: "2026-02", Amount: "20"}}},
		{Id: leisure, Name: "Fun", Budgets: []*transactionpb.SpendingBudget{{Month: "2026-01", Amount: "15"}}},
		{Id: investments, Key: "investments"}, {Id: salary, Name: "Pay", Income: true}}}, nil).AnyTimes()
	// 10 per month, then 1000 the last one, but in June 2025
	tc.EXPECT().GetSpending(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.GetSpendingRequest, _ ...any) (*transactionpb.GetSpendingResponse, error) {
		last, err := time.Parse("2006-01", req.GetMonth())
		require.NoError(t, err)
		response := &transactionpb.GetSpendingResponse{Currency: "EUR"}
		for i := int(req.GetMonths()) - 1; i >= 0; i-- {
			amount := "10"
			if i == 0 && req.GetMonth() != "2025-06" {
				amount = "1000"
			}
			response.Months = append(response.Months, last.AddDate(0, -i, 0).Format("2006-01"))
			response.Totals = append(response.Totals, amount)
			response.Income = append(response.Income, "2000")
			response.Invested = append(response.Invested, "0")
		}
		response.Categories = []*transactionpb.SpendingCategoryTotal{{CategoryId: &groceries, Amounts: response.Totals}}
		response.IncomeCategories = []*transactionpb.SpendingCategoryTotal{{CategoryId: &salary, Amounts: response.Income}}
		return response, nil
	}).AnyTimes()
	tc.EXPECT().ListSpendingPayments(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.ListSpendingPaymentsRequest, _ ...any) (*transactionpb.ListSpendingPaymentsResponse, error) {
		day, err := time.Parse("2006-01", req.GetMonth())
		require.NoError(t, err)
		if req.GetMonth() == "2024-03" { // more than a report lists
			response := &transactionpb.ListSpendingPaymentsResponse{}
			for i := range 2001 {
				response.Payments = append(response.Payments, &transactionpb.SpendingPayment{Date: timestamppb.New(day), Counterparty: fmt.Sprintf("Shop %d.", i), Amount: "1", Currency: "EUR"})
			}
			return response, nil
		}
		return &transactionpb.ListSpendingPaymentsResponse{Payments: []*transactionpb.SpendingPayment{
			{Date: timestamppb.New(day), Counterparty: `<img src=x onerror="alert(1)">`, Amount: "1000", Currency: "EUR", Converted: "1000", CategoryId: &groceries, Counted: true},
			{Date: timestamppb.New(day), Counterparty: "Employer", Amount: "-2000", Currency: "USD"},
		}}, nil
	}).AnyTimes()
	report := func(query string) (page, filename string) {
		response := serve(handlers.ExportSpending, http.MethodGet, "/api/v1/export/spending?lang=en&format=html&"+query, nil, "")
		require.Equal(t, http.StatusOK, response.StatusCode)
		assert.Contains(t, response.Header.Get("Content-Type"), "text/html")
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.NotContains(t, string(body), "<img")
		assert.NotContains(t, string(body), "NaN")
		assert.NotContains(t, string(body), "<no value>")
		return string(body), response.Header.Get("Content-Disposition")
	}

	month, filename := report("month=2026-02")
	assert.Contains(t, filename, "2026-02.html")
	assert.Contains(t, month, "Income and spending · February 2026")
	assert.Equal(t, 2, strings.Count(month, "<svg"))
	for _, want := range []string{"Food &amp; co", "€980.00 over €20.00", "€15.00 left of €15.00", "+9900 % vs Jan 2026", "50 % of the income", "&lt;img src=x",
		"Income by category", ">Pay</td>", "Other income", "your average over 12 months", "You spent €990.00 more.", "+$2,000.00", "Feb 1, 2026"} {
		assert.Contains(t, month, want)
	}
	month, _ = report("month=2026-02&compare=2025-06")
	assert.Contains(t, month, "February 2026 and June 2025")
	assert.Contains(t, month, "You spent €990.00 more.")
	assert.Contains(t, month, "Employer")

	year, filename := report("month=2026-12&months=12")
	assert.Contains(t, filename, "2026.html")
	assert.Contains(t, year, "Income and spending · 2026")
	assert.Equal(t, 1, strings.Count(year, "<svg"))
	rolling, _ := report("month=2025-10&months=12")
	assert.Contains(t, rolling, "November 2024 – October 2025")

	// 10 the month before, 1000 so far this month, which is not over
	current, _ := report("months=2&month=" + time.Now().UTC().Format("2006-01"))
	assert.Contains(t, current, "€1,010.00")
	assert.NotContains(t, current, "€505.00")

	long, _ := report("month=2024-03")
	assert.Contains(t, long, "The 2000 latest payments out of 2001.")
	assert.Contains(t, long, "Shop 1999.")
	assert.NotContains(t, long, "Shop 2000.")
}
