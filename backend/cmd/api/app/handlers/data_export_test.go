package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers"
	"github.com/Zapharaos/fihub-backend/gen/go/brokerpb"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestImportProfile: brokers matched by name, existing accounts reused, transactions only created in new accounts
func TestImportProfile(t *testing.T) {
	ctrl := gomock.NewController(t)
	userID := uuid.New().String()
	brokerID, assetID := uuid.New(), uuid.New()
	tc := setUserClients(ctrl, userID, uuid.Nil)
	bc := mocks.NewMockBrokerServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithBrokerClient(bc)))

	bc.EXPECT().ListBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListBrokersResponse{
		Brokers: []*brokerpb.Broker{{Id: brokerID.String(), Name: "Boursorama"}}}, nil).Times(2)
	bc.EXPECT().ListUserBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListUserBrokersResponse{}, nil)
	bc.EXPECT().CreateBrokerUser(gomock.Any(), gomock.Any()).Return(&brokerpb.CreateBrokerUserResponse{}, nil)
	tc.EXPECT().CreateAsset(gomock.Any(), gomock.Any()).Return(&transactionpb.CreateAssetResponse{
		Asset: &transactionpb.Asset{Id: assetID.String(), Symbol: "CW8"}}, nil)
	tc.EXPECT().ListAccounts(gomock.Any(), gomock.Any()).Return(&transactionpb.ListAccountsResponse{
		Accounts: []*transactionpb.Account{{Id: uuid.New().String(), BrokerId: brokerID.String(), Name: "PEA"}}}, nil)
	newAccount := uuid.New()
	tc.EXPECT().CreateAccount(gomock.Any(), gomock.Any()).Return(&transactionpb.AccountResponse{
		Account: &transactionpb.Account{Id: newAccount.String(), BrokerId: brokerID.String(), Name: "CTO"}}, nil)
	tc.EXPECT().CreateTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ any, req *transactionpb.CreateTransactionRequest, _ ...any) (*transactionpb.CreateTransactionResponse, error) {
			assert.Equal(t, newAccount.String(), req.GetInput().GetAccountId())
			assert.Equal(t, assetID.String(), req.GetInput().GetAssetId())
			return &transactionpb.CreateTransactionResponse{}, nil
		})

	oldPEA, oldCTO, oldAsset := uuid.New(), uuid.New(), uuid.New()
	body := `{"version":1,"brokers":[{"id":"` + uuid.New().String() + `","name":"boursorama"}],
		"assets":[{"id":"` + oldAsset.String() + `","symbol":"CW8","name":"MSCI World","type":"etf"}],
		"accounts":[{"id":"` + oldPEA.String() + `","broker":"Boursorama","name":"pea","type":"pea"},
		            {"id":"` + oldCTO.String() + `","broker":"Boursorama","name":"CTO","type":"cto"}],
		"transactions":[{"account_id":"` + oldPEA.String() + `","asset_id":"` + oldAsset.String() + `","date":"2024-01-02T00:00:00Z","transaction_type":"BUY","quantity":"1","price":"10","fee":"0"},
		                {"account_id":"` + oldCTO.String() + `","asset_id":"` + oldAsset.String() + `","date":"2024-01-02T00:00:00Z","transaction_type":"BUY","quantity":"1","price":"10","fee":"0"}]}`
	response := serve(handlers.ImportProfile, http.MethodPost, "/api/v1/import/profile", strings.NewReader(body), "application/json")
	require.Equal(t, http.StatusOK, response.StatusCode)

	var result handlers.ProfileImportResult
	require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
	assert.Equal(t, handlers.ProfileImportResult{BrokersAdded: 1, AccountsCreated: 1, AccountsExisting: 1, AssetsCreated: 1,
		TransactionsCreated: 1, TransactionsSkipped: 1, Errors: []string{}}, result)
}

func TestImportProfileInvalid(t *testing.T) {
	ctrl := gomock.NewController(t)
	setUserClients(ctrl, uuid.New().String(), uuid.Nil)
	for _, body := range []string{`{"version":2}`, `not json`, `{"version":1,"spending":[` + strings.Repeat(`{},`, 100) + `{}]}`} {
		response := serve(handlers.ImportProfile, http.MethodPost, "/api/v1/import/profile", strings.NewReader(body), "application/json")
		assert.Equal(t, http.StatusBadRequest, response.StatusCode, body)
	}
}

// spendingPets is the spending category chosen by hand for chosenTransaction
const spendingPets, chosenTransaction = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"

func TestExportProfileSpending(t *testing.T) {
	profileExportMocks(t)
	export := func(query string) (bundle handlers.ProfileExport) {
		response := serve(handlers.ExportProfile, http.MethodGet, "/api/v1/export/profile"+query, nil, "")
		require.Equal(t, http.StatusOK, response.StatusCode)
		require.NoError(t, json.NewDecoder(response.Body).Decode(&bundle))
		return
	}
	bundle := export("")
	require.Len(t, bundle.Spending, 1)
	assert.Equal(t, "Pets", bundle.Spending[0].Name)
	assert.Equal(t, []models.SpendingBudget{{Month: "2025-01", Amount: "40"}, {Month: "2026-01", Amount: "50"}}, bundle.Spending[0].Budgets)
	assert.Equal(t, []string{"vet"}, bundle.Spending[0].Rules)
	assert.Equal(t, []string{"2026-01"}, bundle.SpendingChecks)
	assert.Equal(t, map[string]string{"gym": "none"}, bundle.SpendingRecurring)
	require.Len(t, bundle.Transactions, 2)
	assert.Equal(t, spendingPets, bundle.Transactions[0].SpendingCategoryID.String())
	assert.Nil(t, bundle.Transactions[1].SpendingCategoryID)

	bundle = export("?include=transactions")
	assert.Empty(t, bundle.Spending)
	assert.Empty(t, bundle.SpendingChecks)
	assert.Empty(t, bundle.SpendingRecurring)
	assert.Nil(t, bundle.Transactions[0].SpendingCategoryID)
}

// TestImportProfileSpending: what the user already set is kept, the rest is filled, and the choices follow
func TestImportProfileSpending(t *testing.T) {
	ctrl := gomock.NewController(t)
	brokerID, assetID, accountID, transactionID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	groceries, travel, pets := uuid.NewString(), uuid.NewString(), uuid.NewString()
	tc := setUserClients(ctrl, uuid.NewString(), uuid.Nil)
	bc := mocks.NewMockBrokerServiceClient(ctrl)
	uc := mocks.NewMockUserServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithBrokerClient(bc), clients.WithUserClient(uc)))
	uc.EXPECT().GetUser(gomock.Any(), gomock.Any()).Return(&userpb.GetUserResponse{User: &userpb.User{AnalysisCurrency: "EUR"}}, nil)
	broker := &brokerpb.Broker{Id: brokerID, Name: "Bank"}
	bc.EXPECT().ListBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListBrokersResponse{Brokers: []*brokerpb.Broker{broker}}, nil).AnyTimes()
	bc.EXPECT().ListUserBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListUserBrokersResponse{UserBrokers: []*brokerpb.BrokerUser{{UserId: uuid.NewString(), Broker: broker}}}, nil)
	tc.EXPECT().CreateAsset(gomock.Any(), gomock.Any()).Return(&transactionpb.CreateAssetResponse{Asset: &transactionpb.Asset{Id: assetID}}, nil)
	tc.EXPECT().ListAccounts(gomock.Any(), gomock.Any()).Return(&transactionpb.ListAccountsResponse{}, nil)
	tc.EXPECT().CreateAccount(gomock.Any(), gomock.Any()).Return(&transactionpb.AccountResponse{Account: &transactionpb.Account{Id: accountID}}, nil)
	tc.EXPECT().CreateTransaction(gomock.Any(), gomock.Any()).Return(&transactionpb.CreateTransactionResponse{Transaction: &transactionpb.Transaction{Id: transactionID}}, nil)

	tc.EXPECT().ListSpendingCategories(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingCategoriesResponse{Categories: []*transactionpb.SpendingCategory{
		{Id: groceries, Key: "groceries"}, {Id: travel, Key: "travel", Name: "Trips", Icon: "T", Budgets: []*transactionpb.SpendingBudget{{Month: "2026-01", Amount: "10"}}}}}, nil)
	tc.EXPECT().ListSpendingRules(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingRulesResponse{Rules: []*transactionpb.SpendingRule{{Pattern: "Airline", CategoryId: travel}}}, nil)
	// a mock refuses any other call: travel, its budget and its rule are left alone
	tc.EXPECT().UpdateSpendingCategory(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.UpdateSpendingCategoryRequest, _ ...any) (*transactionpb.SpendingCategory, error) {
		assert.Equal(t, []string{groceries, "Food", "F"}, []string{req.GetId(), req.GetName(), req.GetIcon()})
		return &transactionpb.SpendingCategory{Id: groceries, Key: "groceries", Name: "Food", Icon: "F"}, nil
	})
	var budgets []string
	tc.EXPECT().SetSpendingBudgets(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.SetSpendingBudgetsRequest, _ ...any) (*transactionpb.SpendingCategory, error) {
		assert.Equal(t, groceries, req.GetId())
		for _, b := range req.GetBudgets() {
			budgets = append(budgets, b.GetMonth()+" "+b.GetAmount())
		}
		return &transactionpb.SpendingCategory{}, nil
	})
	tc.EXPECT().CreateSpendingCategory(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.CreateSpendingCategoryRequest, _ ...any) (*transactionpb.SpendingCategory, error) {
		if req.GetName() == "Trips" { // a category of the income with the name of one of the spending
			assert.True(t, req.GetIncome())
			return nil, errors.New("spending-category-exists")
		}
		return &transactionpb.SpendingCategory{Id: pets, Name: "Pets"}, nil
	}).Times(2)
	tc.EXPECT().CreateSpendingRule(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.CreateSpendingRuleRequest, _ ...any) (*transactionpb.SpendingRule, error) {
		assert.Equal(t, []string{pets, "vet"}, []string{req.GetCategoryId(), req.GetPattern()})
		return &transactionpb.SpendingRule{}, nil
	})
	tc.EXPECT().SetPaymentCategory(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.SetPaymentCategoryRequest, _ ...any) (*transactionpb.SetPaymentCategoryResponse, error) {
		assert.Equal(t, []string{transactionID, pets}, []string{req.GetTransactionId(), req.GetCategoryId()})
		return &transactionpb.SetPaymentCategoryResponse{}, nil
	})

	tc.EXPECT().GetSpendingAnalysis(gomock.Any(), gomock.Any()).Return(&transactionpb.GetSpendingAnalysisResponse{Choices: map[string]string{"gym": "1m"}}, nil)
	tc.EXPECT().SetRecurringPayee(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.SetRecurringPayeeRequest, _ ...any) (*transactionpb.SetRecurringPayeeResponse, error) {
		assert.Equal(t, "baker", req.GetPayee())
		assert.Equal(t, "3m", req.GetChoice())
		return &transactionpb.SetRecurringPayeeResponse{}, nil
	})
	tc.EXPECT().SetSpendingChecks(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *transactionpb.SetSpendingChecksRequest, _ ...any) (*transactionpb.SetSpendingChecksResponse, error) {
		assert.Equal(t, "2026-02", req.GetMonth())
		assert.True(t, req.GetChecked())
		return &transactionpb.SetSpendingChecksResponse{}, nil
	})

	oldAccount, oldAsset := uuid.NewString(), uuid.NewString()
	body := `{"version":1,"spending_checks":["2026-02"],"spending_recurring":{"gym":"none","baker":"3m"},
		"accounts":[{"id":"` + oldAccount + `","broker":"Bank","name":"Current","type":"bank"}],
		"assets":[{"id":"` + oldAsset + `","symbol":"EUR","name":"Euro","type":"cash"}],
		"spending":[{"id":"` + uuid.NewString() + `","key":"groceries","name":"Food","icon":"F","budgets":[{"month":"2025-01","amount":"150"},{"month":"2026-01","amount":"200"}],"currency":"EUR"},
		            {"id":"` + uuid.NewString() + `","key":"travel","name":"Holidays","icon":"H","budgets":[{"month":"2026-01","amount":"99"}],"currency":"EUR","rules":["airline"]},
		            {"id":"` + uuid.NewString() + `","name":"Trips","income":true},
		            {"id":"` + spendingPets + `","name":"Pets","budgets":[{"month":"2026-01","amount":"50"}],"currency":"USD","rules":["vet"]}],
		"transactions":[{"account_id":"` + oldAccount + `","asset_id":"` + oldAsset + `","date":"2026-02-02T00:00:00Z","transaction_type":"WITHDRAWAL","quantity":"1","price":"10","fee":"0","spending_category_id":"` + spendingPets + `"}]}`
	response := serve(handlers.ImportProfile, http.MethodPost, "/api/v1/import/profile", strings.NewReader(body), "application/json")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var result handlers.ProfileImportResult
	require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
	assert.Equal(t, 1, result.SpendingCreated)
	assert.Equal(t, 2, result.SpendingExisting)
	assert.Equal(t, 1, result.TransactionsCreated)
	assert.Equal(t, []string{"2025-01 150", "2026-01 200"}, budgets)
	assert.Equal(t, []string{"spending category Trips: spending-category-exists", "spending category Pets: budget in USD skipped, your analysis currency is EUR"}, result.Errors)
}

// estate: a property and its loan
func estate() *portfoliopb.GetPropertiesResponse {
	id := "11111111-1111-1111-1111-111111111111"
	return &portfoliopb.GetPropertiesResponse{BaseCurrency: "EUR",
		Properties: []*portfoliopb.PropertyDetail{{Property: &portfoliopb.Property{Id: id, Name: "Flat", Currency: "EUR", PurchasedOn: "2020-06-15",
			PurchasePrice: "200000", Fees: "0", Share: "50", Valuations: []*portfoliopb.PropertyValuation{{Date: "2022-01-01", Value: "220000"}}}}},
		Loans: []*portfoliopb.LoanDetail{{Loan: &portfoliopb.Loan{Id: uuid.NewString(), PropertyId: &id, Name: "Mortgage", Currency: "EUR", Amount: "180000",
			Rate: "1.45", StartedOn: "2020-06-15", Months: 240, Insurance: "25", Share: "50",
			Changes: []*portfoliopb.LoanChange{{Date: "2022-06-15", Repaid: "10000", KeepPayment: true}}}}}}
}

// TestProfileProperties: a bundle is read back, the loans follow their property, and nothing is created twice
func TestProfileProperties(t *testing.T) {
	profileExportMocks(t)
	response := serve(handlers.ExportProfile, http.MethodGet, "/api/v1/export/profile?include=properties", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	exported, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	importInto := func(existing *portfoliopb.GetPropertiesResponse, expect func(pc *mocks.MockPortfolioServiceClient)) (result handlers.ProfileImportResult) {
		ctrl := gomock.NewController(t)
		tc := setUserClients(ctrl, uuid.NewString(), uuid.Nil)
		bc, pc := mocks.NewMockBrokerServiceClient(ctrl), mocks.NewMockPortfolioServiceClient(ctrl)
		clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithBrokerClient(bc), clients.WithPortfolioClient(pc)))
		bc.EXPECT().ListBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListBrokersResponse{}, nil)
		bc.EXPECT().ListUserBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListUserBrokersResponse{}, nil)
		pc.EXPECT().GetProperties(gomock.Any(), gomock.Any()).Return(existing, nil)
		expect(pc)
		response := serve(handlers.ImportProfile, http.MethodPost, "/api/v1/import/profile?include=properties", bytes.NewReader(exported), "application/json")
		require.Equal(t, http.StatusOK, response.StatusCode)
		require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
		assert.Empty(t, result.Errors)
		return result
	}

	created := uuid.NewString()
	result := importInto(&portfoliopb.GetPropertiesResponse{}, func(pc *mocks.MockPortfolioServiceClient) {
		pc.EXPECT().SaveProperty(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *portfoliopb.SavePropertyRequest, _ ...any) (*portfoliopb.Property, error) {
			assert.Empty(t, req.GetProperty().GetId(), "created")
			assert.Equal(t, "220000", req.GetProperty().GetValuations()[0].GetValue())
			return &portfoliopb.Property{Id: created}, nil
		})
		pc.EXPECT().SaveLoan(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *portfoliopb.SaveLoanRequest, _ ...any) (*portfoliopb.Loan, error) {
			assert.Equal(t, created, req.GetLoan().GetPropertyId())
			assert.Nil(t, req.GetLoan().Payment)
			assert.Equal(t, "10000", req.GetLoan().GetChanges()[0].GetRepaid())
			assert.True(t, req.GetLoan().GetChanges()[0].GetKeepPayment())
			return &portfoliopb.Loan{}, nil
		})
	})
	assert.Equal(t, 2, result.PropertiesCreated)
	result = importInto(estate(), func(*mocks.MockPortfolioServiceClient) {})
	assert.Equal(t, 0, result.PropertiesCreated)
	assert.Equal(t, 2, result.PropertiesExisting)
}

// savingGoals: a goal on every account, a goal on one account
func savingGoals(accountID string) *portfoliopb.GetGoalsResponse {
	day := "2030-01-01"
	return &portfoliopb.GetGoalsResponse{Goals: []*portfoliopb.GoalDetail{
		{Goal: &portfoliopb.Goal{Id: uuid.NewString(), Name: "Retirement", Kind: "value", Currency: "EUR", Target: "500000", StartDate: "2026-01-01", Share: "60", AllAccounts: true}},
		{Goal: &portfoliopb.Goal{Id: uuid.NewString(), Name: "House", Kind: "saving", Currency: "EUR", Target: "50000", StartDate: "2026-01-01", TargetDate: &day, Share: "40", AccountIds: []string{accountID}}},
	}}
}

// TestProfileGoals: a goal follows its accounts to their new ids, and the ones the user already has are kept
func TestProfileGoals(t *testing.T) {
	brokerID, accountID, _, _ := profileExportMocks(t)
	response := serve(handlers.ExportProfile, http.MethodGet, "/api/v1/export/profile?include=accounts,goals", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	exported, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	ctrl := gomock.NewController(t)
	tc := setUserClients(ctrl, uuid.NewString(), uuid.Nil)
	bc, pc := mocks.NewMockBrokerServiceClient(ctrl), mocks.NewMockPortfolioServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithBrokerClient(bc), clients.WithPortfolioClient(pc)))
	broker, imported := &brokerpb.Broker{Id: brokerID.String(), Name: "Boursorama"}, uuid.NewString()
	bc.EXPECT().ListBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListBrokersResponse{Brokers: []*brokerpb.Broker{broker}}, nil).AnyTimes()
	bc.EXPECT().ListUserBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListUserBrokersResponse{UserBrokers: []*brokerpb.BrokerUser{{UserId: uuid.NewString(), Broker: broker}}}, nil)
	tc.EXPECT().ListAccounts(gomock.Any(), gomock.Any()).Return(&transactionpb.ListAccountsResponse{}, nil)
	tc.EXPECT().CreateAccount(gomock.Any(), gomock.Any()).Return(&transactionpb.AccountResponse{Account: &transactionpb.Account{Id: imported}}, nil)
	existing := savingGoals(accountID.String())
	existing.Goals = existing.Goals[:1]
	pc.EXPECT().GetGoals(gomock.Any(), gomock.Any()).Return(existing, nil)
	pc.EXPECT().SaveGoal(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *portfoliopb.SaveGoalRequest, _ ...any) (*portfoliopb.Goal, error) {
		assert.Empty(t, req.GetGoal().GetId(), "created")
		assert.Equal(t, "House", req.GetGoal().GetName())
		assert.Equal(t, []string{imported}, req.GetGoal().GetAccountIds())
		assert.Equal(t, []string{"saving", "40", "2030-01-01"}, []string{req.GetGoal().GetKind(), req.GetGoal().GetShare(), req.GetGoal().GetTargetDate()})
		return req.GetGoal(), nil
	})
	response = serve(handlers.ImportProfile, http.MethodPost, "/api/v1/import/profile?include=accounts,goals", bytes.NewReader(exported), "application/json")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var result handlers.ProfileImportResult
	require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
	assert.Empty(t, result.Errors)
	assert.Equal(t, []int{1, 1}, []int{result.GoalsCreated, result.GoalsExisting})
}

// profileExportMocks: one broker, one account with transactions on two assets
func profileExportMocks(t *testing.T) (brokerID, accountID, assetA, assetB uuid.UUID) {
	ctrl := gomock.NewController(t)
	brokerID, accountID, assetA, assetB = uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tc := setUserClients(ctrl, uuid.New().String(), uuid.Nil)
	bc := mocks.NewMockBrokerServiceClient(ctrl)
	pc := mocks.NewMockPortfolioServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithBrokerClient(bc), clients.WithPortfolioClient(pc)))
	pc.EXPECT().GetProperties(gomock.Any(), gomock.Any()).Return(estate(), nil).AnyTimes()
	pc.EXPECT().GetGoals(gomock.Any(), gomock.Any()).Return(savingGoals(accountID.String()), nil).AnyTimes()
	broker := &brokerpb.Broker{Id: brokerID.String(), Name: "Boursorama"}
	bc.EXPECT().ListBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListBrokersResponse{Brokers: []*brokerpb.Broker{broker}}, nil).AnyTimes()
	bc.EXPECT().ListUserBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListUserBrokersResponse{
		UserBrokers: []*brokerpb.BrokerUser{{UserId: uuid.New().String(), Broker: broker}}}, nil).AnyTimes()
	tc.EXPECT().ListAccounts(gomock.Any(), gomock.Any()).Return(&transactionpb.ListAccountsResponse{
		Accounts: []*transactionpb.Account{{Id: accountID.String(), BrokerId: brokerID.String(), Name: "PEA", Type: "pea"}}}, nil).AnyTimes()
	tc.EXPECT().ListTransactions(gomock.Any(), gomock.Any()).Return(&transactionpb.ListTransactionsResponse{Transactions: []*transactionpb.Transaction{
		{Id: chosenTransaction, AccountId: accountID.String(), BrokerId: brokerID.String(), AssetId: assetA.String(), Date: timestamppb.Now(), Quantity: "1"},
		{Id: uuid.New().String(), AccountId: accountID.String(), BrokerId: brokerID.String(), AssetId: assetB.String(), Date: timestamppb.Now(), Quantity: "2"},
	}}, nil).AnyTimes()
	tc.EXPECT().GetAsset(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ any, req *transactionpb.GetAssetRequest, _ ...any) (*transactionpb.GetAssetResponse, error) {
			return &transactionpb.GetAssetResponse{Asset: &transactionpb.Asset{Id: req.GetId(), Symbol: "S-" + req.GetId()[:4]}}, nil
		}).AnyTimes()
	tc.EXPECT().ListSpendingCategories(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingCategoriesResponse{
		Categories: []*transactionpb.SpendingCategory{{Id: spendingPets, Name: "Pets", Budget: "50",
			Budgets: []*transactionpb.SpendingBudget{{Month: "2025-01", Amount: "40"}, {Month: "2026-01", Amount: "50"}}}}}, nil).AnyTimes()
	tc.EXPECT().ListSpendingRules(gomock.Any(), gomock.Any()).Return(&transactionpb.ListSpendingRulesResponse{
		Rules: []*transactionpb.SpendingRule{{Id: uuid.NewString(), Pattern: "vet", CategoryId: spendingPets}}}, nil).AnyTimes()
	tc.EXPECT().GetSpending(gomock.Any(), gomock.Any()).Return(&transactionpb.GetSpendingResponse{FirstYear: 9999,
		Checks: []*transactionpb.SpendingCheck{{Month: "2026-01"}, {Month: "2026-02", Changed: true}}}, nil).AnyTimes()
	tc.EXPECT().GetSpendingAnalysis(gomock.Any(), gomock.Any()).Return(&transactionpb.GetSpendingAnalysisResponse{Choices: map[string]string{"gym": "none"}}, nil).AnyTimes()
	tc.EXPECT().ListPaymentCategories(gomock.Any(), gomock.Any()).Return(&transactionpb.ListPaymentCategoriesResponse{
		Categories: map[string]string{chosenTransaction: spendingPets}}, nil).AnyTimes()
	return
}

func TestExportProfileAssetFilter(t *testing.T) {
	_, accountID, assetA, _ := profileExportMocks(t)
	response := serve(handlers.ExportProfile, http.MethodGet, "/api/v1/export/profile?asset_id="+assetA.String(), nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var bundle handlers.ProfileExport
	require.NoError(t, json.NewDecoder(response.Body).Decode(&bundle))
	require.Len(t, bundle.Accounts, 1)
	assert.Equal(t, accountID, bundle.Accounts[0].ID)
	require.Len(t, bundle.Assets, 1)
	assert.Equal(t, assetA, bundle.Assets[0].ID)
	assert.Len(t, bundle.Transactions, 1)
	assert.Len(t, bundle.Brokers, 1)
}

// TestExportPositions: filtered on the assets, CSV with the account names and comma decimals
func TestExportPositions(t *testing.T) {
	ctrl := gomock.NewController(t)
	tc := setUserClients(ctrl, uuid.New().String(), uuid.Nil)
	pc := mocks.NewMockPortfolioServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithPortfolioClient(pc)))
	accountID, kept := uuid.New().String(), uuid.New().String()
	pc.EXPECT().GetPositions(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ any, req *portfoliopb.GetPositionsRequest, _ ...any) (*portfoliopb.GetPositionsResponse, error) {
			assert.Equal(t, []string{accountID}, req.GetAccountIds())
			return &portfoliopb.GetPositionsResponse{Date: "2026-12-15", Positions: []*portfoliopb.Position{
				{AssetId: kept, Symbol: "CW8", Quantity: "1.5", MarketValue: "180.25",
					Accounts: []*portfoliopb.PositionAccount{{AccountName: "PEA"}, {AccountName: "CTO"}}},
				{AssetId: uuid.New().String(), Symbol: "BTC", Quantity: "0.1", MarketValue: "9000"},
			}}, nil
		})
	target := "/api/v1/export/positions?format=csv&delimiter=semicolon&decimal_separator=comma&columns=asset_symbol,accounts,quantity,market_value" +
		"&account_id=" + accountID + "&asset_id=" + kept
	response := serve(handlers.ExportPositions, http.MethodGet, target, nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, `attachment; filename="fihub_positions_PEA-CTO_CW8_2026-12-15.csv"; filename*=UTF-8''fihub_positions_PEA-CTO_CW8_2026-12-15.csv`, response.Header.Get("Content-Disposition"))
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	require.Len(t, lines, 2) // header + the kept asset
	assert.Equal(t, "CW8;PEA, CTO;1,5;180,25", strings.TrimSpace(lines[1]))
}

func TestGetExportTree(t *testing.T) {
	brokerID, accountID, assetA, assetB := profileExportMocks(t)
	response := serve(handlers.GetExportTree, http.MethodGet, "/api/v1/export/tree", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var tree []handlers.ExportTreeBroker
	require.NoError(t, json.NewDecoder(response.Body).Decode(&tree))
	require.Len(t, tree, 1)
	assert.Equal(t, brokerID, tree[0].ID)
	require.Len(t, tree[0].Accounts, 1)
	assert.Equal(t, accountID, tree[0].Accounts[0].ID)
	require.Len(t, tree[0].Accounts[0].Assets, 2)
	assert.Equal(t, []uuid.UUID{assetA, assetB}, []uuid.UUID{tree[0].Accounts[0].Assets[0].ID, tree[0].Accounts[0].Assets[1].ID})
}

// TestExportPositionsWithTransactions: one JSON object with both tables, CSV refused
func TestExportPositionsWithTransactions(t *testing.T) {
	ctrl := gomock.NewController(t)
	m := mocks.NewMockApiUtils(ctrl)
	m.EXPECT().GetUserIDFromContext(gomock.Any()).Return(uuid.New().String(), true).AnyTimes()
	handlers.ReplaceGlobals(m)
	brokerID, accountID := uuid.NewString(), uuid.NewString()
	tc := mocks.NewMockTransactionServiceClient(ctrl)
	tc.EXPECT().ListTransactions(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ any, req *transactionpb.ListTransactionsRequest, _ ...any) (*transactionpb.ListTransactionsResponse, error) {
			assert.Equal(t, []string{accountID}, req.GetAccountIds())
			return &transactionpb.ListTransactionsResponse{Transactions: sampleProtoTransactions(brokerID), Total: 2}, nil
		})
	bc := mocks.NewMockBrokerServiceClient(ctrl)
	bc.EXPECT().ListBrokers(gomock.Any(), gomock.Any()).Return(&brokerpb.ListBrokersResponse{Brokers: []*brokerpb.Broker{{Id: brokerID, Name: "Broker"}}}, nil)
	pc := mocks.NewMockPortfolioServiceClient(ctrl)
	pc.EXPECT().GetPositions(gomock.Any(), gomock.Any()).Return(&portfoliopb.GetPositionsResponse{
		Date: "2026-12-15", Positions: []*portfoliopb.Position{{AssetId: uuid.NewString(), Symbol: "CW8", Quantity: "1.5"}},
	}, nil).Times(2)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithBrokerClient(bc), clients.WithPortfolioClient(pc)))

	base := "/api/v1/export/positions?transactions=true&tx_preset=compact&columns=asset_symbol,quantity&account_id=" + accountID
	response := serve(handlers.ExportPositions, http.MethodGet, base+"&format=json", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var body struct {
		Positions    []map[string]string `json:"positions"`
		Transactions []map[string]string `json:"transactions"`
	}
	require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
	assert.Equal(t, []map[string]string{{"asset_symbol": "CW8", "quantity": "1.5"}}, body.Positions)
	require.Len(t, body.Transactions, 2)
	assert.Len(t, body.Transactions[0], 9) // compact preset

	response = serve(handlers.ExportPositions, http.MethodGet, base+"&format=csv", nil, "")
	assert.Equal(t, http.StatusBadRequest, response.StatusCode)
}

// TestExportForeignAccounts: the accounts whose country is unknown are left out, formulas are neutralized
func TestExportForeignAccounts(t *testing.T) {
	ctrl := gomock.NewController(t)
	tc := setUserClients(ctrl, uuid.New().String(), uuid.Nil)
	pc := mocks.NewMockPortfolioServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithTransactionClient(tc), clients.WithPortfolioClient(pc)))
	opened := "2020-01-31"
	pc.EXPECT().GetTaxReport(gomock.Any(), gomock.Any()).Return(&portfoliopb.GetTaxReportResponse{Year: 2024,
		ForeignAccounts: []*portfoliopb.ForeignAccount{
			{Name: "=TR", Type: "cto", Kind: "bank", Institution: "Trade Republic Bank GmbH", Country: "DE", Number: "DE89", OpenedAt: &opened},
			{Name: "Unknown", Type: "bank", Kind: "bank", Missing: []string{"country"}},
		}}, nil)
	response := serve(handlers.ExportForeignAccounts, http.MethodGet, "/api/v1/export/foreign-accounts?format=csv&delimiter=semicolon&year=2024", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, response.Header.Get("Content-Disposition"), "2024.csv")
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[1], "Trade Republic Bank GmbH;DE;;;DE89;2020-01-31;;cto;")
	assert.NotContains(t, lines[1], ";=TR")

	response = serve(handlers.ExportForeignAccounts, http.MethodGet, "/api/v1/export/foreign-accounts?format=csv", nil, "")
	assert.Equal(t, http.StatusBadRequest, response.StatusCode)
}
