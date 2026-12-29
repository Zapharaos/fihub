package handlers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestExportSpending: the months to come are left out, money out is negative and a missing rate is not zero
func TestExportSpending(t *testing.T) {
	ctrl := gomock.NewController(t)
	tc := setUserClients(ctrl, uuid.New().String(), uuid.Nil)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc)))
	groceries, investments, salary := uuid.NewString(), uuid.NewString(), uuid.NewString()
	tc.EXPECT().ListSpendingCategories(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingCategoriesResponse{Categories: []*transactionpb.SpendingCategory{
		{Id: groceries, Key: "groceries"}, {Id: investments, Key: "investments"}, {Id: salary, Key: "salary", Income: true}}}, nil).AnyTimes()
	tc.EXPECT().GetSpending(gomock.Any(), gomock.Any()).Return(&transactionpb.GetSpendingResponse{
		Months: []string{"2026-01", "2026-02", "2999-01"}, Totals: []string{"10", "30.5", "0"}, Income: []string{"100", "0", "0"}, Invested: []string{"0", "20", "0"},
		Categories:       []*transactionpb.SpendingCategoryTotal{{CategoryId: &groceries, Amounts: []string{"10", "0.5", "0"}}, {Amounts: []string{"0", "30", "0"}}},
		IncomeCategories: []*transactionpb.SpendingCategoryTotal{{CategoryId: &salary, Amounts: []string{"90", "0", "0"}}, {Amounts: []string{"10", "0", "0"}}},
		Checks:           []*transactionpb.SpendingCheck{{Month: "2026-01"}, {Month: "2026-02", Changed: true}}}, nil).AnyTimes()
	day := timestamppb.Now()
	tc.EXPECT().ListSpendingPayments(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingPaymentsResponse{Payments: []*transactionpb.SpendingPayment{
		{Date: day, Counterparty: "=SHOP", Amount: "10", Currency: "EUR", Converted: "10", CategoryId: &groceries, Counted: true},
		{Date: day, Counterparty: "Employer", Amount: "-100", Currency: "USD", CategoryId: &salary},
		{Date: day, Counterparty: "Broker", Amount: "20", Currency: "EUR", Converted: "20", CategoryId: &investments},
	}}, nil).AnyTimes()
	export := func(format string) []byte {
		response := serve(handlers.ExportSpending, http.MethodGet, "/api/v1/export/spending?lang=en&month=2026-02&months=2&format="+format, nil, "")
		require.Equal(t, http.StatusOK, response.StatusCode)
		assert.Contains(t, response.Header.Get("Content-Disposition"), "."+format)
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return body
	}

	var got map[string][]map[string]string
	require.NoError(t, json.Unmarshal(export("json"), &got))
	require.Len(t, got["summary"], 3)
	assert.Equal(t, map[string]string{"month": "2026-01", "income": "100", "spending": "10", "saved": "90", "invested": "0", "checked": "yes"}, got["summary"][0])
	assert.Equal(t, "changed", got["summary"][1]["checked"])
	assert.Equal(t, "59.5", got["summary"][2]["saved"])
	assert.Equal(t, map[string]string{"category": "groceries", "2026-01": "10", "2026-02": "0.5", "total": "10.5"}, got["categories"][0])
	assert.Equal(t, "Uncategorized", got["categories"][1]["category"])
	assert.Equal(t, "40.5", got["categories"][2]["total"])
	assert.Equal(t, map[string]string{"category": "salary", "2026-01": "90", "2026-02": "0", "total": "90"}, got["income"][0])
	assert.Equal(t, []string{"Other income", "100"}, []string{got["income"][1]["category"], got["income"][2]["total"]})
	assert.Equal(t, "salary", got["payments"][1]["category"])
	assert.Equal(t, "-10", got["payments"][0]["amount"])
	assert.Equal(t, []string{"spending", "income", "investment"}, []string{got["payments"][0]["kind"], got["payments"][1]["kind"], got["payments"][2]["kind"]})

	lines := strings.Split(strings.TrimSpace(string(export("csv"))), "\n")
	require.Len(t, lines, 4)
	assert.Contains(t, lines[1], "'=SHOP")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(lines[2]), "100,USD,"), lines[2])

	book, err := excelize.OpenReader(bytes.NewReader(export("xlsx")))
	require.NoError(t, err)
	assert.Equal(t, []string{"summary", "categories", "income", "payments"}, book.GetSheetList())
	value, err := book.GetCellValue("categories", "D2")
	require.NoError(t, err)
	assert.Equal(t, "10.5", value)

	for _, query := range []string{"format=doc", "format=html&month=13", "format=pdf&months=121", "format=csv&months=0"} {
		assert.Equal(t, http.StatusBadRequest, serve(handlers.ExportSpending, http.MethodGet, "/api/v1/export/spending?"+query, nil, "").StatusCode)
	}
}
