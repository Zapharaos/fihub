package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/authcookie"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/router"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/server"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/gen/go/pricingpb"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The tools are called as an assistant does: over HTTP, through the router, with a token. Only this path checks the
// arguments and the answers against the schemas.

const (
	alice, aliceToken = "11111111-1111-1111-1111-111111111111", "fihub_mcp_alice"
	bob, bobToken     = "22222222-2222-2222-2222-222222222222", "fihub_mcp_bob"
	sessionToken      = "session"
	brokenToken       = "broken"
	id                = "33333333-3333-3333-3333-333333333333"
)

type args = map[string]any

// tools lists every tool with arguments it accepts
var tools = map[string]args{
	"account_list":          {},
	"position_list":         {"account_ids": []string{id}, "date": "2026-01-31"},
	"performance_get":       {"period": "1Y", "benchmark_asset_id": id},
	"allocation_get":        {"group_by": "currency"},
	"income_get":            {"from": "2026-01-01", "to": "2026-06-30"},
	"tax_report_get":        {"year": 2025},
	"transaction_list":      {"types": []string{"buy"}, "asset_ids": []string{id}, "broker_ids": []string{id}, "sources": []string{"api"}, "min_amount": "10.5", "max_amount": "20", "from": "2026-01-01", "to": "2026-01-31"},
	"analysis_get":          {},
	"signal_list":           {"severities": []string{"critical"}},
	"sale_simulate":         {"account_id": id, "asset_id": id, "quantity": 1.5},
	"position_analysis_get": {"period": "6M"},
	"top_flop_get":          {"period": "1M", "limit": 3},
	"benchmark_list":        {},
	"rebalance_simulate":    {"extra_cash": 1000, "allow_sales": true},
	"compare_get":           {"a": "account:" + id, "b": "asset:" + id},
	"value_history_get":     {"group_by": "account", "broker_ids": []string{id}},
	"net_worth_get":         {"from": "2026-01-01"},
	"goals_get":             {},
	"position_history_get":  {"asset_id": id},
	"price_history_get":     {"asset_id": id, "granularity": "week"},
	"cash_flow_get":         {"from": "2026-01-01", "to": "2026-01-31"},
}

type userRequest interface{ GetUserId() string }

// backend records the requests received by the services
type backend struct {
	url         string
	last        any
	owners      map[string]bool
	usage       []*authpb.RecordMCPUsageRequest
	usageErr    error
	accounts    *transactionpb.ListAccountsResponse
	rebalance   *portfoliopb.RebalanceResponse
	err         error
	signals     *portfoliopb.GetAnalysisSignalsResponse
	transaction *transactionpb.ListTransactionsResponse
}

func answer[Req, Res any](b *backend, res func() Res) func(context.Context, Req, ...grpc.CallOption) (Res, error) {
	return func(_ context.Context, req Req, _ ...grpc.CallOption) (Res, error) {
		b.last = req
		if r, ok := any(req).(userRequest); ok {
			b.owners[r.GetUserId()] = true
		}
		return res(), b.err
	}
}

func empty[T any]() *T { return new(T) }

func start(t *testing.T) *backend {
	t.Helper()
	viper.Set("API_BASE_PATH", "/api/v1")
	ctrl, one := gomock.NewController(t), gomock.Any()
	b := &backend{signals: &portfoliopb.GetAnalysisSignalsResponse{}, transaction: &transactionpb.ListTransactionsResponse{},
		owners: map[string]bool{}, accounts: &transactionpb.ListAccountsResponse{}, rebalance: &portfoliopb.RebalanceResponse{}}

	auth := mocks.NewMockAuthServiceClient(ctrl)
	auth.EXPECT().ValidateToken(one, one).DoAndReturn(func(_ context.Context, in *authpb.ValidateTokenRequest, _ ...grpc.CallOption) (*authpb.ValidateTokenResponse, error) {
		switch in.GetToken() {
		case aliceToken:
			return &authpb.ValidateTokenResponse{UserId: alice, PersonalAccessToken: true, TokenId: "token-" + alice}, nil
		case bobToken:
			return &authpb.ValidateTokenResponse{UserId: bob, PersonalAccessToken: true, TokenId: "token-" + bob}, nil
		case sessionToken:
			return &authpb.ValidateTokenResponse{UserId: alice}, nil
		case brokenToken:
			return nil, status.Error(codes.Unavailable, "database down")
		}
		return nil, status.Error(codes.Unauthenticated, "invalid token")
	}).AnyTimes()

	auth.EXPECT().RecordMCPUsage(one, one).DoAndReturn(func(_ context.Context, in *authpb.RecordMCPUsageRequest, _ ...grpc.CallOption) (*authpb.RecordMCPUsageResponse, error) {
		b.usage = append(b.usage, in)
		return &authpb.RecordMCPUsageResponse{}, b.usageErr
	}).AnyTimes()

	p := mocks.NewMockPortfolioServiceClient(ctrl)
	p.EXPECT().GetAccountSummaries(one, one).DoAndReturn(answer[*portfoliopb.GetAccountSummariesRequest](b, empty[portfoliopb.GetAccountSummariesResponse])).AnyTimes()
	p.EXPECT().GetPositions(one, one).DoAndReturn(answer[*portfoliopb.GetPositionsRequest](b, empty[portfoliopb.GetPositionsResponse])).AnyTimes()
	p.EXPECT().GetPerformance(one, one).DoAndReturn(answer[*portfoliopb.GetPerformanceRequest](b, empty[portfoliopb.GetPerformanceResponse])).AnyTimes()
	p.EXPECT().GetAllocation(one, one).DoAndReturn(answer[*portfoliopb.GetAllocationRequest](b, empty[portfoliopb.GetAllocationResponse])).AnyTimes()
	p.EXPECT().GetIncome(one, one).DoAndReturn(answer[*portfoliopb.GetIncomeRequest](b, empty[portfoliopb.GetIncomeResponse])).AnyTimes()
	p.EXPECT().GetTaxReport(one, one).DoAndReturn(answer[*portfoliopb.GetTaxReportRequest](b, func() *portfoliopb.GetTaxReportResponse {
		return &portfoliopb.GetTaxReportResponse{Warnings: []string{"oversold: 2 (BTC)"},
			ForeignAccounts: []*portfoliopb.ForeignAccount{{Name: "Livret", Number: "DE89370400440532013000"}}}
	})).AnyTimes()
	p.EXPECT().GetAnalysisPortfolio(one, one).DoAndReturn(answer[*portfoliopb.GetAnalysisPortfolioRequest](b, empty[portfoliopb.GetAnalysisPortfolioResponse])).AnyTimes()
	p.EXPECT().GetAnalysisSignals(one, one).DoAndReturn(answer[*portfoliopb.GetAnalysisSignalsRequest](b, func() *portfoliopb.GetAnalysisSignalsResponse { return b.signals })).AnyTimes()
	p.EXPECT().SimulateSale(one, one).DoAndReturn(answer[*portfoliopb.SimulateSaleRequest](b, func() *portfoliopb.SimulateSaleResponse {
		return &portfoliopb.SimulateSaleResponse{Tax: &portfoliopb.SaleTax{Regime: "pea_closed_5y", NotesKeys: []string{"analysis.tax.pea_over_5y", "analysis.tax.estimate"}}}
	})).AnyTimes()
	p.EXPECT().GetAnalysisPositions(one, one).DoAndReturn(answer[*portfoliopb.GetAnalysisPositionsRequest](b, func() *portfoliopb.GetAnalysisPositionsResponse {
		return &portfoliopb.GetAnalysisPositionsResponse{Items: []*portfoliopb.AnalysisPosition{{AssetId: id, Sparkline: []float64{1, 2},
			ScoreBreakdown: []*portfoliopb.AnalysisScoreComponent{{Key: "risk_adjusted", DetailKey: "analysis.score.risk_adjusted"}}}}}
	})).AnyTimes()
	p.EXPECT().GetTopFlop(one, one).DoAndReturn(answer[*portfoliopb.GetTopFlopRequest](b, empty[portfoliopb.GetTopFlopResponse])).AnyTimes()
	p.EXPECT().GetAnalysisBenchmarks(one, one).DoAndReturn(answer[*portfoliopb.GetAnalysisBenchmarksRequest](b, empty[portfoliopb.GetAnalysisBenchmarksResponse])).AnyTimes()
	p.EXPECT().Rebalance(one, one).DoAndReturn(answer[*portfoliopb.RebalanceRequest](b, func() *portfoliopb.RebalanceResponse { return b.rebalance })).AnyTimes()
	p.EXPECT().GetStatus(one, one).DoAndReturn(answer[*portfoliopb.GetStatusRequest](b, func() *portfoliopb.GetStatusResponse {
		return &portfoliopb.GetStatusResponse{BaseCurrency: "USD", AsOf: "2026-12-22", Pending: true}
	})).AnyTimes()
	p.EXPECT().CompareAnalysis(one, one).DoAndReturn(answer[*portfoliopb.CompareAnalysisRequest](b, empty[portfoliopb.CompareAnalysisResponse])).AnyTimes()
	p.EXPECT().GetValueSeries(one, one).DoAndReturn(answer[*portfoliopb.GetValueSeriesRequest](b, empty[portfoliopb.GetValueSeriesResponse])).AnyTimes()
	p.EXPECT().GetGoals(one, one).DoAndReturn(answer[*portfoliopb.GetGoalsRequest](b, empty[portfoliopb.GetGoalsResponse])).AnyTimes()
	p.EXPECT().GetNetWorth(one, one).DoAndReturn(answer[*portfoliopb.GetNetWorthRequest](b, empty[portfoliopb.GetNetWorthResponse])).AnyTimes()
	p.EXPECT().GetAssetPosition(one, one).DoAndReturn(answer[*portfoliopb.GetAssetPositionRequest](b, empty[portfoliopb.GetAssetPositionResponse])).AnyTimes()
	prices := mocks.NewMockPricingServiceClient(ctrl)
	prices.EXPECT().GetAssetPrices(one, one).DoAndReturn(answer[*pricingpb.GetAssetPricesRequest](b, func() *pricingpb.GetAssetPricesResponse {
		return &pricingpb.GetAssetPricesResponse{Prices: []*pricingpb.AssetPrice{
			{Date: "2026-01-02", Close: "1", Currency: "EUR"}, {Date: "2026-01-31", Close: "2", Currency: "EUR"}, {Date: "2026-02-01", Close: "3", Currency: "EUR"},
		}}
	})).AnyTimes()
	tx := mocks.NewMockTransactionServiceClient(ctrl)
	tx.EXPECT().ListTransactions(one, one).DoAndReturn(answer[*transactionpb.ListTransactionsRequest](b, func() *transactionpb.ListTransactionsResponse { return b.transaction })).AnyTimes()

	tx.EXPECT().ListAccounts(one, one).DoAndReturn(answer[*transactionpb.ListAccountsRequest](b, func() *transactionpb.ListAccountsResponse { return b.accounts })).AnyTimes()
	tx.EXPECT().GetCashFlow(one, one).DoAndReturn(answer[*transactionpb.GetCashFlowRequest](b, empty[transactionpb.GetCashFlowResponse])).AnyTimes()

	t.Cleanup(clients.ReplaceGlobals(clients.NewClients(clients.WithAuthClient(auth), clients.WithPortfolioClient(p), clients.WithTransactionClient(tx), clients.WithPricingClient(prices))))
	srv := httptest.NewServer(router.New(server.Config{Security: true}))
	t.Cleanup(srv.Close)
	b.url = srv.URL + "/api/v1/mcp"
	return b
}

type bearer string

func (token bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}

func (b *backend) connect(t *testing.T, token string) *mcpsdk.ClientSession {
	t.Helper()
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), &mcpsdk.StreamableClientTransport{
		Endpoint: b.url, HTTPClient: &http.Client{Transport: bearer(token)}, DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call runs a tool and returns its JSON answer or, if it failed, the error shown to the assistant
func call(t *testing.T, s *mcpsdk.ClientSession, tool string, in args) (out string, toolError string) {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: tool, Arguments: in})
	require.NoError(t, err, tool)
	text := res.Content[0].(*mcpsdk.TextContent).Text
	if res.IsError {
		return "", text
	}
	return text, ""
}

func TestToolsReadTheDataOfTheTokenOwner(t *testing.T) {
	b := start(t)
	sessions := map[string]*mcpsdk.ClientSession{alice: b.connect(t, aliceToken), bob: b.connect(t, bobToken)}

	list, err := sessions[alice].ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, list.Tools, len(tools), "every tool must be in the tools of this test")
	assert.Less(t, len(asJSON(t, list)), 16<<10, "clients load this list in the context of the model")
	for _, tool := range list.Tools {
		assert.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
		assert.NotContains(t, asJSON(t, tool.InputSchema), "user", tool.Name)
	}

	for name, in := range tools {
		for owner, session := range sessions {
			b.last, b.owners = nil, map[string]bool{}
			_, toolError := call(t, session, name, in)
			require.Empty(t, toolError, name)
			require.NotNil(t, b.last, name)
			want := map[string]bool{owner: true}
			if name == "price_history_get" {
				want = map[string]bool{} // the prices are common to every user
			}
			assert.Equal(t, want, b.owners, name)
		}
		// the owner cannot be chosen by the assistant
		forged := args{"user_id": bob}
		for key, value := range in {
			forged[key] = value
		}
		b.last = nil
		_, toolError := call(t, sessions[alice], name, forged)
		assert.NotEmpty(t, toolError, name)
		assert.Nil(t, b.last, name)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

func TestTransactionList(t *testing.T) {
	b := start(t)
	s := b.connect(t, aliceToken)
	iban := "FR7630006000011234567890189"
	b.transaction = &transactionpb.ListTransactionsResponse{Total: 40, Page: 2, PageSize: 1, Transactions: []*transactionpb.Transaction{{
		Id: id, UserId: alice, AssetId: id, Date: timestamppb.Now(), TransactionType: transactionpb.TransactionType_BUY,
		Quantity: "0.10000001", Price: "19.5", Currency: "EUR", CounterpartyIban: &iban,
	}}}

	out, toolError := call(t, s, "transaction_list", tools["transaction_list"])
	require.Empty(t, toolError)
	assert.Contains(t, out, `"quantity":"0.10000001"`)
	assert.Contains(t, out, `"type":"BUY"`)
	assert.Contains(t, out, `"total":40`)
	assert.NotContains(t, out, iban)
	request := b.last.(*transactionpb.ListTransactionsRequest)
	assert.Equal(t, []string{id}, request.GetBrokerIds())
	assert.Equal(t, []string{"api"}, request.GetSources())
	assert.Equal(t, "10.5-20", request.GetMinAmount()+"-"+request.GetMaxAmount())
	assert.Equal(t, "2026-01-31T23:59:59.999999999Z", request.GetTo().AsTime().Format("2006-01-02T15:04:05.999999999Z07:00"), "the last day is included")

	for _, in := range []args{{"types": []string{"nope"}}, {"from": "yesterday"}, {"to": "31/01/2026"}, {"page_size": 201}} {
		b.last = nil
		_, toolError = call(t, s, "transaction_list", in)
		assert.NotEmpty(t, toolError, in)
		assert.Nil(t, b.last, in)
	}
}

func TestAccountListFreshness(t *testing.T) {
	b := start(t)
	failed := "error"
	b.accounts = &transactionpb.ListAccountsResponse{Accounts: []*transactionpb.Account{{Id: id, LastSyncStatus: &failed}, {Id: alice}}}
	out, toolError := call(t, b.connect(t, aliceToken), "account_list", nil)
	require.Empty(t, toolError)
	assert.Contains(t, out, `"pending":true`)
	assert.Contains(t, out, `"syncs":[{"account_id":"`+id+`","last_success_at":"","last_status":"error"}]`)
}

func TestRebalanceMoves(t *testing.T) {
	b := start(t)
	b.rebalance = &portfoliopb.RebalanceResponse{Moves: []*portfoliopb.RebalanceMove{{AccountId: id, AssetId: id, Action: "buy", Quantity: 2}}}
	out, toolError := call(t, b.connect(t, aliceToken), "rebalance_simulate", nil)
	require.Empty(t, toolError)
	assert.Contains(t, out, `"asset_id":"`+id+`"`)
}

func TestCashFlowRequest(t *testing.T) {
	b := start(t)
	s := b.connect(t, aliceToken)
	_, toolError := call(t, s, "cash_flow_get", tools["cash_flow_get"])
	require.Empty(t, toolError)
	request := b.last.(*transactionpb.GetCashFlowRequest)
	assert.Equal(t, "USD", request.GetCurrency(), "converted to the currency of the user")
	assert.Equal(t, 31, request.GetTo().AsTime().Day(), "the last day is included")
	_, toolError = call(t, s, "cash_flow_get", args{"from": "yesterday"})
	assert.Equal(t, "date-invalid", toolError)
}

func TestHistoriesAreThinned(t *testing.T) {
	b := start(t)
	s := b.connect(t, aliceToken)
	for granularity, want := range map[string][]string{
		"":     {"2026-01-31", "2026-02-01"},
		"week": {"2026-01-02", "2026-02-01"},
		"day":  {"2026-01-02", "2026-01-31", "2026-02-01"},
	} {
		out, toolError := call(t, s, "price_history_get", args{"asset_id": id, "granularity": granularity})
		require.Empty(t, toolError)
		var answer struct {
			Prices []struct{ Date, Close string }
		}
		require.NoError(t, json.Unmarshal([]byte(out), &answer), "the closes are strings")
		var days []string
		for _, p := range answer.Prices {
			days = append(days, p.Date)
		}
		assert.Equal(t, want, days, granularity)
	}
	_, toolError := call(t, s, "price_history_get", args{"asset_id": id, "granularity": "year"})
	assert.Equal(t, "granularity-invalid", toolError)
}

// TestUsageIsCounted: every call that ran is counted for its token, and a broken counter does not lose the answer
func TestUsageIsCounted(t *testing.T) {
	b := start(t)
	s := b.connect(t, aliceToken)
	b.usageErr = errors.New("database down")
	_, toolError := call(t, s, "signal_list", nil)
	assert.Empty(t, toolError)
	b.err = status.Error(codes.NotFound, "asset-not-found")
	_, toolError = call(t, s, "price_history_get", args{"asset_id": id})
	assert.NotEmpty(t, toolError)

	require.Len(t, b.usage, 2)
	for i, want := range []*authpb.RecordMCPUsageRequest{{Tool: "signal_list"}, {Tool: "price_history_get", Failed: true}} {
		assert.Equal(t, "token-"+alice, b.usage[i].GetTokenId())
		assert.Equal(t, want.GetTool(), b.usage[i].GetTool())
		assert.Equal(t, want.GetFailed(), b.usage[i].GetFailed())
	}
}

// TestCodesAreExplained: the codes the UI translates must reach the assistant as sentences
func TestCodesAreExplained(t *testing.T) {
	b := start(t)
	s := b.connect(t, aliceToken)
	b.signals = &portfoliopb.GetAnalysisSignalsResponse{Items: []*portfoliopb.AnalysisSignal{{TitleKey: "analysis.signals.idle_cash.title"}}}
	b.rebalance = &portfoliopb.RebalanceResponse{Moves: []*portfoliopb.RebalanceMove{{ReasonKey: "analysis.rebalance.tax_harvest"}}}
	for tool, want := range map[string]string{
		"signal_list":           "uninvested cash",
		"rebalance_simulate":    "Selling at a loss",
		"sale_simulate":         "PEA (5 years or more)",
		"position_analysis_get": "Sharpe ratio",
		"tax_report_get":        "only those held are counted, purchases are probably missing: 2 (BTC)",
	} {
		out, toolError := call(t, s, tool, tools[tool])
		require.Empty(t, toolError, tool)
		assert.Contains(t, out, want, tool)
		assert.NotContains(t, out, "analysis.", tool)
	}
}

// TestTaxReportHidesAccountNumbers: the assistant gets the foreign accounts without their IBAN
func TestTaxReportHidesAccountNumbers(t *testing.T) {
	b := start(t)
	out, toolError := call(t, b.connect(t, aliceToken), "tax_report_get", tools["tax_report_get"])
	require.Empty(t, toolError)
	assert.Contains(t, out, "Livret")
	assert.NotContains(t, out, "DE89370400440532013000")
}

func TestPerformanceDatesWithoutPeriod(t *testing.T) {
	b := start(t)
	_, toolError := call(t, b.connect(t, aliceToken), "performance_get", args{"from": "2026-01-01"})
	require.Empty(t, toolError)
	assert.Equal(t, "CUSTOM", b.last.(*portfoliopb.GetPerformanceRequest).GetPeriod())
}

func TestSignalParams(t *testing.T) {
	b := start(t)
	b.signals = &portfoliopb.GetAnalysisSignalsResponse{Items: []*portfoliopb.AnalysisSignal{{Id: id, Rule: "overweight", ParamsJson: `{"weight":0.4}`}}}
	out, toolError := call(t, b.connect(t, aliceToken), "signal_list", nil)
	require.Empty(t, toolError)
	assert.Contains(t, out, `"params":{"weight":0.4}`)
}

func TestToolErrors(t *testing.T) {
	b := start(t)
	s := b.connect(t, aliceToken)
	for want, err := range map[string]error{
		"no-position":                      status.Error(codes.NotFound, "no-position"),
		"account-invalid":                  status.Error(codes.InvalidArgument, "account-invalid"),
		"internal error, try again later":  status.Error(codes.Internal, "pq: secret detail"),
		"internal error, try again later ": errors.New("secret detail"),
	} {
		b.err = err
		_, toolError := call(t, s, "sale_simulate", tools["sale_simulate"])
		assert.Equal(t, strings.TrimSpace(want), toolError)
	}
}

func TestAuthentication(t *testing.T) {
	b := start(t)
	post := func(prepare func(r *http.Request)) int {
		r, err := http.NewRequest(http.MethodPost, b.url, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		require.NoError(t, err)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		prepare(r)
		res, err := http.DefaultClient.Do(r)
		require.NoError(t, err)
		_ = res.Body.Close()
		return res.StatusCode
	}
	header := func(token string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
	}

	assert.Equal(t, http.StatusOK, post(header(aliceToken)))
	assert.Equal(t, http.StatusUnauthorized, post(func(*http.Request) {}))
	assert.Equal(t, http.StatusUnauthorized, post(header("fihub_mcp_"+uuid.NewString())))
	assert.Equal(t, http.StatusUnauthorized, post(header(sessionToken)), "the token of a session")
	assert.Equal(t, http.StatusServiceUnavailable, post(header(brokenToken)), "an outage must not look like a bad token")
	for _, value := range []string{sessionToken, aliceToken} {
		assert.Equal(t, http.StatusUnauthorized, post(func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: authcookie.Name, Value: value})
		}), "a cookie")
	}

	// unknown tokens are limited by address, before they reach the database
	limited := false
	for i := 0; i < 400 && !limited; i++ {
		limited = post(header("wrong")) == http.StatusTooManyRequests
	}
	assert.True(t, limited, "wrong tokens are not rate limited")
}

func TestLimitPerUser(t *testing.T) {
	b := start(t)
	status := func(token string) int {
		r, err := http.NewRequest(http.MethodGet, b.url, nil)
		require.NoError(t, err)
		res, err := (&http.Client{Transport: bearer(token)}).Do(r)
		require.NoError(t, err)
		_ = res.Body.Close()
		return res.StatusCode
	}
	for range 120 {
		require.Equal(t, http.StatusMethodNotAllowed, status(aliceToken))
	}
	assert.Equal(t, http.StatusTooManyRequests, status(aliceToken))
	assert.Equal(t, http.StatusMethodNotAllowed, status(bobToken), "another user is not limited")
}
