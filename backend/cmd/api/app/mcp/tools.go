package mcp

import (
	"context"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/gen/go/pricingpb"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/analysis"
	"github.com/Zapharaos/fihub-backend/internal/analysis/rebalance"
	"github.com/Zapharaos/fihub-backend/internal/analysis/simulate"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type noInput struct{}

type accountsInput struct {
	AccountIDs []string `json:"account_ids,omitempty" jsonschema:"Only these accounts (ids from account_list). Omit for all."`
}

type positionsInput struct {
	accountsInput
	Date string `json:"date,omitempty" jsonschema:"Day, YYYY-MM-DD. Omit for the latest."`
}

type allocationInput struct {
	positionsInput
	GroupBy string `json:"group_by,omitempty" jsonschema:"asset (default), account, broker, asset_class, currency or country"`
}

type periodInput struct {
	accountsInput
	From string `json:"from,omitempty" jsonschema:"First day, YYYY-MM-DD"`
	To   string `json:"to,omitempty" jsonschema:"Last day, YYYY-MM-DD"`
}

type namedPeriodInput struct {
	periodInput
	Period string `json:"period,omitempty" jsonschema:"1D, 7D, 1M, 3M, YTD, 1Y, 3Y or ALL (default). Omit it to use from and to."`
}

// period returns CUSTOM when only dates are given: the services ignore the dates of any other period
func (in namedPeriodInput) period() string {
	if in.Period == "" && (in.From != "" || in.To != "") {
		return "CUSTOM"
	}
	return in.Period
}

type topFlopInput struct {
	namedPeriodInput
	Limit int32 `json:"limit,omitempty" jsonschema:"Positions in each list: 5 by default, 50 at most"`
}

type positionAnalysisInput struct {
	positionsInput
	Period string `json:"period,omitempty" jsonschema:"1M, 3M, 6M, YTD, 1Y (default) or ALL, ending on date"`
}

type rebalanceInput struct {
	accountsInput
	ExtraCash  float64 `json:"extra_cash,omitempty" jsonschema:"Amount to invest on top of the cash of the accounts, in the base currency"`
	AllowSales bool    `json:"allow_sales,omitempty" jsonschema:"Also propose sales. Default: purchases only."`
}

type cashFlowInput struct {
	AccountID string `json:"account_id,omitempty" jsonschema:"Only this bank account (id from account_list). Omit for all."`
	From      string `json:"from,omitempty" jsonschema:"First day, YYYY-MM-DD"`
	To        string `json:"to,omitempty" jsonschema:"Last day, YYYY-MM-DD"`
}

type compareInput struct {
	A           string `json:"a" jsonschema:"asset:<id>, account:<id> or broker:<id>. An index of benchmark_list is an asset."`
	B           string `json:"b" jsonschema:"Same as a"`
	Period      string `json:"period,omitempty" jsonschema:"1M, 3M, 6M, YTD, 1Y (default) or ALL"`
	Granularity string `json:"granularity,omitempty" jsonschema:"Spacing of the points: month (default), week or day"`
}

type valueHistoryInput struct {
	periodInput
	BrokerIDs   []string `json:"broker_ids,omitempty" jsonschema:"Only the accounts of these brokers (broker_id of account_list)"`
	GroupBy     string   `json:"group_by,omitempty" jsonschema:"total (default), account, broker, asset, asset_class, currency or country"`
	Granularity string   `json:"granularity,omitempty" jsonschema:"Spacing of the points: month (default), week or day"`
}

type netWorthInput struct {
	From        string `json:"from,omitempty" jsonschema:"First day, YYYY-MM-DD"`
	To          string `json:"to,omitempty" jsonschema:"Last day, YYYY-MM-DD"`
	Granularity string `json:"granularity,omitempty" jsonschema:"Spacing of the points: month (default), week or day"`
}

type positionHistoryInput struct {
	accountsInput
	AssetID     string `json:"asset_id" jsonschema:"Asset held now or in the past (id from position_list or transaction_list)"`
	Granularity string `json:"granularity,omitempty" jsonschema:"month (default) or week: the last change of each. day: every change."`
}

type priceHistoryInput struct {
	AssetID     string `json:"asset_id" jsonschema:"Asset (id from position_list, transaction_list or benchmark_list)"`
	From        string `json:"from,omitempty" jsonschema:"First day, YYYY-MM-DD. Default: one year before to."`
	To          string `json:"to,omitempty" jsonschema:"Last day, YYYY-MM-DD. Default: today."`
	Granularity string `json:"granularity,omitempty" jsonschema:"Spacing of the prices: month (default), week or day"`
}

type performanceInput struct {
	namedPeriodInput
	BenchmarkAssetID string `json:"benchmark_asset_id,omitempty" jsonschema:"Index to compare with (id from benchmark_list)"`
	Granularity      string `json:"granularity,omitempty" jsonschema:"Spacing of the points: month (default), week or day. Prefer month for long periods."`
}

type taxInput struct {
	Year int32 `json:"year" jsonschema:"Calendar year, e.g. 2026"`
}

type signalsInput struct {
	Severities []string `json:"severities,omitempty" jsonschema:"critical, warning, positive, info. Omit for all."`
}

type saleInput struct {
	AccountID string   `json:"account_id" jsonschema:"Account holding the asset (id from account_list)"`
	AssetID   string   `json:"asset_id" jsonschema:"Asset to sell (id from position_list)"`
	Quantity  *float64 `json:"quantity,omitempty" jsonschema:"Quantity to sell. Omit for the whole position."`
}

type transactionsInput struct {
	periodInput
	AssetIDs  []string `json:"asset_ids,omitempty" jsonschema:"Only these assets (ids from position_list)"`
	BrokerIDs []string `json:"broker_ids,omitempty" jsonschema:"Only these brokers (broker_id of account_list)"`
	Sources   []string `json:"sources,omitempty" jsonschema:"How they were added: manual, csv (file import) or api (synchronization)"`
	MinAmount string   `json:"min_amount,omitempty" jsonschema:"Smallest total amount (price), e.g. 1000.50, in the currency of the transaction"`
	MaxAmount string   `json:"max_amount,omitempty" jsonschema:"Largest total amount (price)"`
	Types     []string `json:"types,omitempty" jsonschema:"BUY, SELL, DEPOSIT, WITHDRAWAL, DIVIDEND, INTEREST, FEE, TRANSFER_IN, TRANSFER_OUT, STAKING_REWARD, SPLIT, SAVEBACK, ROUND_UP, SAVINGS_PLAN"`
	Search    string   `json:"search,omitempty" jsonschema:"Free text"`
	Sort      string   `json:"sort,omitempty" jsonschema:"date, price, quantity or asset, prefixed by - for descending. Default: -date."`
	Page      int32    `json:"page,omitempty" jsonschema:"Page number, from 1"`
	PageSize  int32    `json:"page_size,omitempty" jsonschema:"Transactions per page: 25 by default, 200 at most"`
}

type priceHistory struct {
	Prices []models.AssetPrice `json:"prices"`
}

// accounts adds to the summaries what tells how fresh they are
type accounts struct {
	models.PortfolioSummaries
	AsOf       string        `json:"as_of"`
	ComputedAt string        `json:"computed_at"`
	Pending    bool          `json:"pending"`
	Syncs      []accountSync `json:"syncs"`
}

type accountSync struct {
	AccountID     string  `json:"account_id"`
	LastSuccessAt string  `json:"last_success_at"`
	LastStatus    *string `json:"last_status"`
}

// transaction is what an assistant needs of a models.Transaction. The IBAN of the counterparty is left out on purpose.
type transaction struct {
	ID               string  `json:"id"`
	Date             string  `json:"date"`
	Type             string  `json:"type"`
	AccountID        string  `json:"account_id"`
	AccountName      string  `json:"account_name"`
	AssetID          string  `json:"asset_id"`
	AssetSymbol      string  `json:"asset_symbol"`
	AssetName        string  `json:"asset_name"`
	Quantity         string  `json:"quantity"`
	Price            string  `json:"price"`
	PriceUnit        string  `json:"price_unit"`
	Currency         string  `json:"currency"`
	Fee              string  `json:"fee"`
	FeeCurrency      string  `json:"fee_currency"`
	Notes            *string `json:"notes"`
	CounterpartyName *string `json:"counterparty_name"`
	RemittanceInfo   *string `json:"remittance_info"`
}

func toTransaction(t models.Transaction) transaction {
	return transaction{
		ID: t.ID.String(), Date: t.Date.UTC().Format(time.RFC3339), Type: string(t.Type),
		AccountID: t.AccountID.String(), AccountName: t.Account.Name,
		AssetID: t.AssetID.String(), AssetSymbol: t.Asset.Symbol, AssetName: t.Asset.Name,
		Quantity: t.Quantity.String(), Price: t.Price.String(), PriceUnit: t.PriceUnit.String(), Currency: t.Currency,
		Fee: t.Fee.String(), FeeCurrency: t.FeeCurrency,
		Notes: t.Notes, CounterpartyName: t.CounterpartyName, RemittanceInfo: t.RemittanceInfo,
	}
}

func registerTools(s *mcpsdk.Server) {
	addTool(s, "account_list", "List the accounts with their value, cash, cost, gains, income, fees and return since the first transaction, and how fresh the figures are. Start here: it gives the account ids. pending means a new computation is queued; syncs holds the last synchronization of the accounts that have one (last_success_at empty: never succeeded). Tell the user when the figures are outdated or a synchronization failed.", listAccounts)
	addTool(s, "position_list", "List the assets held on a day: quantity, average cost, price, value, gains, weight and split by account. Gives the asset ids.",
		func(ctx context.Context, userID string, in positionsInput) (models.PortfolioPositions, error) {
			response, err := clients.C().Portfolio().GetPositions(ctx, &portfoliopb.GetPositionsRequest{UserId: userID, AccountIds: in.AccountIDs, Date: in.Date})
			return mappers.PortfolioPositionsFromProto(response), err
		})
	addTool(s, "performance_get", "Get the gain, returns (twr, xirr), income and fees over a period, with the value over time and an optional benchmark (null when asked: its prices are unknown over the period).",
		func(ctx context.Context, userID string, in performanceInput) (models.PortfolioPerformance, error) {
			response, err := clients.C().Portfolio().GetPerformance(ctx, &portfoliopb.GetPerformanceRequest{
				UserId: userID, AccountIds: in.AccountIDs, Period: in.period(), From: in.From, To: in.To,
				BenchmarkAssetId: in.BenchmarkAssetID, Granularity: orMonth(in.Granularity),
			})
			return mappers.PortfolioPerformanceFromProto(response), err
		})
	addTool(s, "allocation_get", "Get the split of the portfolio value by asset, account, broker, asset class, currency or country.",
		func(ctx context.Context, userID string, in allocationInput) (models.PortfolioAllocation, error) {
			response, err := clients.C().Portfolio().GetAllocation(ctx, &portfoliopb.GetAllocationRequest{UserId: userID, AccountIds: in.AccountIDs, Date: in.Date, GroupBy: in.GroupBy})
			return mappers.PortfolioAllocationFromProto(response), err
		})
	addTool(s, "income_get", "Get the dividends, interest and staking rewards received per month. Default: the last 12 months.",
		func(ctx context.Context, userID string, in periodInput) (models.PortfolioIncome, error) {
			response, err := clients.C().Portfolio().GetIncome(ctx, &portfoliopb.GetIncomeRequest{UserId: userID, AccountIds: in.AccountIDs, From: in.From, To: in.To})
			return mappers.PortfolioIncomeFromProto(response), err
		})
	addTool(s, "tax_report_get", "Get the French tax aid of a year, in EUR: crypto disposals (form 2086), securities sales (form 2074), the state of the PEA, life insurance, PER and PEE accounts, and the accounts held outside France (form 3916).",
		func(ctx context.Context, userID string, in taxInput) (models.PortfolioTaxReport, error) {
			response, err := clients.C().Portfolio().GetTaxReport(ctx, &portfoliopb.GetTaxReportRequest{UserId: userID, Year: in.Year})
			report := mappers.PortfolioTaxReportFromProto(response)
			for i := range report.Warnings {
				report.Warnings[i] = explainWarning(report.Warnings[i])
			}
			// account numbers and IBANs are not given to an assistant
			for i := range report.ForeignAccounts {
				report.ForeignAccounts[i].Number = ""
			}
			return report, err
		})
	addTool(s, "transaction_list", "Search the transactions, newest first, page by page. total is the number of matches; price is the total amount and price_unit the price of one unit.", listTransactions)
	addTool(s, "analysis_get", "Get the risk analysis of the portfolio: volatility, drawdown, Sharpe ratio, concentration, breakdowns, correlations, near-duplicate positions and drift from the targets.",
		func(ctx context.Context, userID string, in positionsInput) (analysis.PortfolioReport, error) {
			response, err := clients.C().Portfolio().GetAnalysisPortfolio(ctx, &portfoliopb.GetAnalysisPortfolioRequest{UserId: userID, AccountIds: in.AccountIDs, Date: in.Date})
			return mappers.AnalysisPortfolioFromProto(response), err
		})
	addTool(s, "position_analysis_get", "Compare the positions: return, volatility, drawdown, beta, excess return over their benchmark, contribution to the gain and to the risk, and score out of 100 with its details.",
		func(ctx context.Context, userID string, in positionAnalysisInput) (analysis.PositionsReport, error) {
			response, err := clients.C().Portfolio().GetAnalysisPositions(ctx, &portfoliopb.GetAnalysisPositionsRequest{UserId: userID, AccountIds: in.AccountIDs, Date: in.Date, Period: in.Period})
			report := mappers.AnalysisPositionsFromProto(response)
			for i := range report.Items {
				report.Items[i].Sparkline = nil // a drawing: only noise for an assistant
				for j := range report.Items[i].ScoreBreakdown {
					report.Items[i].ScoreBreakdown[j].DetailKey = explain(report.Items[i].ScoreBreakdown[j].DetailKey)
				}
			}
			return report, err
		})
	addTool(s, "top_flop_get", "Get the best and worst positions of a period by gain, in amount and in %.",
		func(ctx context.Context, userID string, in topFlopInput) (models.PortfolioTopFlop, error) {
			response, err := clients.C().Portfolio().GetTopFlop(ctx, &portfoliopb.GetTopFlopRequest{
				UserId: userID, AccountIds: in.AccountIDs, Period: in.period(), From: in.From, To: in.To, Limit: in.Limit,
			})
			return mappers.PortfolioTopFlopFromProto(response), err
		})
	addTool(s, "benchmark_list", "List the indices to compare a performance with. overrides gives the index each asset held is compared with.",
		func(ctx context.Context, userID string, _ noInput) (analysis.BenchmarksReport, error) {
			response, err := clients.C().Portfolio().GetAnalysisBenchmarks(ctx, &portfoliopb.GetAnalysisBenchmarksRequest{UserId: userID})
			return mappers.AnalysisBenchmarksFromProto(response), err
		})
	addTool(s, "rebalance_simulate", "Propose trades that bring the portfolio closer to the allocation targets of the user, without placing them. before and after hold the targets and the weights; before is empty when the user has set no target (done on the Analysis page of Fihub).", simulateRebalance)
	addTool(s, "cash_flow_get", "Get the income and expenses per month and the main counterparties, for bank accounts only (account_count 0: none). Transfers between accounts of the user are excluded. Default: the last 12 months.", getCashFlow)
	addTool(s, "compare_get", "Compare two assets, accounts, brokers or indices over the days they have in common: return, volatility, drawdown, correlation, and what two accounts or brokers hold in common.",
		func(ctx context.Context, userID string, in compareInput) (analysis.CompareReport, error) {
			response, err := clients.C().Portfolio().CompareAnalysis(ctx, &portfoliopb.CompareAnalysisRequest{UserId: userID, A: in.A, B: in.B, Period: in.Period})
			if err != nil {
				return analysis.CompareReport{}, err
			}
			report := mappers.AnalysisCompareFromProto(response)
			report.Points, err = lastOfEach(report.Points, in.Granularity, func(p analysis.ComparePoint) string { return p.Date })
			return report, err
		})
	addTool(s, "value_history_get", "Get the value over time, in total or per account, broker, asset, asset class, currency or country. For returns, use performance_get.",
		func(ctx context.Context, userID string, in valueHistoryInput) (models.PortfolioValueSeries, error) {
			response, err := clients.C().Portfolio().GetValueSeries(ctx, &portfoliopb.GetValueSeriesRequest{
				UserId: userID, AccountIds: in.AccountIDs, BrokerIds: in.BrokerIDs, From: in.From, To: in.To,
				GroupBy: in.GroupBy, Granularity: orMonth(in.Granularity),
			})
			return mappers.PortfolioValueSeriesFromProto(response), err
		})
	addTool(s, "net_worth_get", "Get the net worth over time: accounts + property - loans, for the share of the user. The other tools leave property and loans out.",
		func(ctx context.Context, userID string, in netWorthInput) (models.NetWorth, error) {
			response, err := clients.C().Portfolio().GetNetWorth(ctx, &portfoliopb.GetNetWorthRequest{UserId: userID, From: in.From, To: in.To, Granularity: orMonth(in.Granularity)})
			return mappers.NetWorthFromProto(response), err
		})
	addTool(s, "goals_get", "Get the savings goals: progress, monthly saving needed, and a projection in three scenarios, in the money of today. The returns are assumptions of the user, not forecasts.",
		func(ctx context.Context, userID string, _ noInput) (models.Goals, error) {
			response, err := clients.C().Portfolio().GetGoals(ctx, &portfoliopb.GetGoalsRequest{UserId: userID})
			return mappers.GoalsFromProto(response), err
		})
	addTool(s, "position_history_get", "Get how the quantity and the average cost of a position changed over time, and its current state.",
		func(ctx context.Context, userID string, in positionHistoryInput) (models.PortfolioAssetPosition, error) {
			response, err := clients.C().Portfolio().GetAssetPosition(ctx, &portfoliopb.GetAssetPositionRequest{UserId: userID, AssetId: in.AssetID, AccountIds: in.AccountIDs})
			if err != nil {
				return models.PortfolioAssetPosition{}, err
			}
			position := mappers.PortfolioAssetPositionFromProto(response)
			position.History, err = lastOfEach(position.History, in.Granularity, func(p models.PortfolioCostPoint) string { return p.Date })
			return position, err
		})
	addTool(s, "price_history_get", "Get the market prices of an asset or an index over time, oldest first. Empty: no price known.",
		// the prices are common to every user
		func(ctx context.Context, _ string, in priceHistoryInput) (priceHistory, error) {
			response, err := clients.C().Pricing().GetAssetPrices(ctx, &pricingpb.GetAssetPricesRequest{AssetId: in.AssetID, Start: in.From, End: in.To})
			if err != nil {
				return priceHistory{}, err
			}
			prices, err := lastOfEach(mappers.AssetPricesFromProto(response.GetPrices()), in.Granularity, func(p models.AssetPrice) string { return p.Date })
			return priceHistory{Prices: prices}, err
		})
	addTool(s, "signal_list", "List the current findings of the analysis rules. title_key explains the finding and params holds its figures.",
		func(ctx context.Context, userID string, in signalsInput) (analysis.SignalsReport, error) {
			response, err := clients.C().Portfolio().GetAnalysisSignals(ctx, &portfoliopb.GetAnalysisSignalsRequest{UserId: userID, Severities: in.Severities})
			report := mappers.AnalysisSignalsFromProto(response)
			for i := range report.Items {
				report.Items[i].TitleKey = explain(report.Items[i].TitleKey)
			}
			return report, err
		})
	addTool(s, "sale_simulate", "Estimate a sale without placing it: proceeds, fees, gain, French tax for the type of account, and weight of the position afterwards.",
		func(ctx context.Context, userID string, in saleInput) (simulate.Result, error) {
			response, err := clients.C().Portfolio().SimulateSale(ctx, &portfoliopb.SimulateSaleRequest{UserId: userID, AccountId: in.AccountID, AssetId: in.AssetID, Quantity: in.Quantity})
			result := mappers.SimulateSaleFromProto(response)
			result.Tax.Regime = explain(result.Tax.Regime)
			for i := range result.Tax.NotesKeys {
				result.Tax.NotesKeys[i] = explain(result.Tax.NotesKeys[i])
			}
			return result, err
		})
}

func orMonth(granularity string) string {
	if granularity == "" {
		return portfolio.GranularityMonth
	}
	return granularity
}

// lastOfEach keeps the last of the items of each month (default), week or day; items are sorted by day
func lastOfEach[T any](items []T, granularity string, day func(T) string) ([]T, error) {
	granularity = orMonth(granularity)
	if granularity != portfolio.GranularityMonth && granularity != portfolio.GranularityWeek && granularity != portfolio.GranularityDay {
		return nil, status.Error(codes.InvalidArgument, "granularity-invalid")
	}
	out := []T{}
	var last time.Time
	for _, item := range items {
		date, err := models.ParseDay(day(item))
		if err != nil {
			return nil, err
		}
		bucket := portfolio.BucketStart(date, granularity)
		if len(out) > 0 && bucket.Equal(last) {
			out[len(out)-1] = item
		} else {
			out = append(out, item)
		}
		last = bucket
	}
	return out, nil
}

func listAccounts(ctx context.Context, userID string, _ noInput) (accounts, error) {
	var none accounts
	summaries, err := clients.C().Portfolio().GetAccountSummaries(ctx, &portfoliopb.GetAccountSummariesRequest{UserId: userID, GroupBy: "account"})
	if err != nil {
		return none, err
	}
	state, err := clients.C().Portfolio().GetStatus(ctx, &portfoliopb.GetStatusRequest{UserId: userID})
	if err != nil {
		return none, err
	}
	archived := false
	list, err := clients.C().Transaction().ListAccounts(ctx, &transactionpb.ListAccountsRequest{UserId: userID, Archived: &archived})
	if err != nil {
		return none, err
	}
	out := accounts{PortfolioSummaries: mappers.PortfolioSummariesFromProto(summaries),
		AsOf: state.GetAsOf(), ComputedAt: state.GetComputedAt(), Pending: state.GetPending(), Syncs: []accountSync{}}
	for _, a := range mappers.AccountsFromProto(list.GetAccounts()) {
		if a.LastSyncAt == nil && a.LastSyncStatus == nil {
			continue
		}
		sync := accountSync{AccountID: a.ID.String(), LastStatus: a.LastSyncStatus}
		if a.LastSyncAt != nil {
			sync.LastSuccessAt = a.LastSyncAt.Format(time.RFC3339)
		}
		out.Syncs = append(out.Syncs, sync)
	}
	return out, nil
}

func simulateRebalance(ctx context.Context, userID string, in rebalanceInput) (rebalance.Result, error) {
	response, err := clients.C().Portfolio().Rebalance(ctx, &portfoliopb.RebalanceRequest{
		UserId: userID, AccountIds: in.AccountIDs, ExtraCash: in.ExtraCash, AllowSales: in.AllowSales,
	})
	result := mappers.RebalanceFromProto(response)
	for i := range result.Moves {
		result.Moves[i].ReasonKey = explain(result.Moves[i].ReasonKey)
	}
	return result, err
}

func getCashFlow(ctx context.Context, userID string, in cashFlowInput) (models.CashFlow, error) {
	from, to, err := dayRange(in.From, in.To)
	if err != nil {
		return models.CashFlow{}, err
	}
	// without a currency, the amounts of the accounts would not be converted
	state, err := clients.C().Portfolio().GetStatus(ctx, &portfoliopb.GetStatusRequest{UserId: userID})
	if err != nil {
		return models.CashFlow{}, err
	}
	response, err := clients.C().Transaction().GetCashFlow(ctx, &transactionpb.GetCashFlowRequest{
		UserId: userID, AccountId: &in.AccountID, From: from, To: to, Currency: state.GetBaseCurrency(),
	})
	return mappers.CashFlowFromProto(response), err
}

// dayRange converts optional days; the last one is included
func dayRange(from, to string) (*timestamppb.Timestamp, *timestamppb.Timestamp, error) {
	var start, end *timestamppb.Timestamp
	if from != "" {
		day, err := models.ParseDay(from)
		if err != nil {
			return nil, nil, status.Error(codes.InvalidArgument, "date-invalid")
		}
		start = timestamppb.New(day)
	}
	if to != "" {
		day, err := models.ParseDay(to)
		if err != nil {
			return nil, nil, status.Error(codes.InvalidArgument, "date-invalid")
		}
		end = timestamppb.New(day.AddDate(0, 0, 1).Add(-time.Nanosecond))
	}
	return start, end, nil
}

func listTransactions(ctx context.Context, userID string, in transactionsInput) (models.Page[transaction], error) {
	var none models.Page[transaction]
	if in.PageSize > models.MaxPageSize {
		return none, status.Error(codes.InvalidArgument, models.ErrPageInvalid.Error())
	}
	request := &transactionpb.ListTransactionsRequest{
		UserId: userID, AccountIds: in.AccountIDs, AssetIds: in.AssetIDs, BrokerIds: in.BrokerIDs, Sources: in.Sources,
		MinAmount: in.MinAmount, MaxAmount: in.MaxAmount, Search: in.Search, Sort: in.Sort, Page: in.Page, PageSize: in.PageSize,
	}
	for _, value := range in.Types {
		t := models.TransactionType(strings.ToUpper(value))
		if ok, err := t.IsValid(); !ok {
			return none, status.Error(codes.InvalidArgument, err.Error())
		}
		request.Types = append(request.Types, mappers.TransactionTypeToProto(t))
	}
	var err error
	if request.From, request.To, err = dayRange(in.From, in.To); err != nil {
		return none, err
	}

	response, err := clients.C().Transaction().ListTransactions(ctx, request)
	if err != nil {
		return none, err
	}
	items := make([]transaction, 0, len(response.GetTransactions()))
	for _, t := range mappers.TransactionsFromProto(response.GetTransactions()) {
		items = append(items, toTransaction(t))
	}
	return models.NewPage(items, response.GetTotal(), int(response.GetPage()), int(response.GetPageSize())), nil
}
