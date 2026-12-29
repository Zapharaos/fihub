package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"sort"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/transaction/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/bankclass"
	"github.com/Zapharaos/fihub-backend/internal/fx"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// spendingDefaultMonths is the default period of the spending view
const spendingDefaultMonths = 6

// spendingError converts an error to a gRPC status error
func spendingError(err error) error {
	switch {
	case errors.Is(err, models.ErrSpendingNameInvalid), errors.Is(err, models.ErrSpendingIconInvalid), errors.Is(err, models.ErrSpendingPatternInvalid),
		errors.Is(err, models.ErrSpendingBudgetInvalid), errors.Is(err, models.ErrSpendingPayeeInvalid),
		errors.Is(err, models.ErrSpendingCategoryInvalid), errors.Is(err, models.ErrSpendingPeriodInvalid),
		errors.Is(err, models.ErrSpendingLimitExceeded), errors.Is(err, models.ErrUserIDInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, models.ErrSpendingCategoryExists), errors.Is(err, models.ErrSpendingRuleExists):
		return status.Error(codes.Aborted, err.Error())
	case errors.Is(err, models.ErrSpendingCategoryNotFound), errors.Is(err, models.ErrSpendingRuleNotFound):
		return status.Error(codes.NotFound, err.Error())
	}
	zap.L().Error("Spending", zap.Error(err))
	return status.Error(codes.Internal, "Failed to process the spending request")
}

// parseSpendingIDs parses the user id and the id of a request (a malformed id cannot exist: notFound)
func parseSpendingIDs(user, id string, notFound error) (uuid.UUID, uuid.UUID, error) {
	userID, err := uuid.Parse(user)
	if err != nil {
		return uuid.Nil, uuid.Nil, models.ErrUserIDInvalid
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, uuid.Nil, notFound
	}
	return userID, parsed, nil
}

// spendingMonth parses a month (YYYY-MM; empty: the current one) and returns its first day
func spendingMonth(value string, now time.Time) (time.Time, error) {
	if value == "" {
		return monthStart(now), nil
	}
	month, err := time.Parse(monthLayout, value)
	if err != nil {
		return time.Time{}, models.ErrSpendingPeriodInvalid
	}
	return month, nil
}

// spendingPeriod returns the first month of a period of count months (0: defaultCount) and the month after its last one
func spendingPeriod(lastMonth string, count, defaultCount int) (first, end time.Time, months int, err error) {
	last, err := spendingMonth(lastMonth, time.Now())
	if err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	if count == 0 {
		count = defaultCount
	}
	if count < 0 || count > models.SpendingMaxMonths {
		return time.Time{}, time.Time{}, 0, models.ErrSpendingPeriodInvalid
	}
	return last.AddDate(0, 1-count, 0), last.AddDate(0, 1, 0), count, nil
}

// spendingRows loads the bank transactions in [from, to) and what is needed to categorize them
func spendingRows(userID uuid.UUID, from, to time.Time) ([]models.TransactionStatsRow, int64, bankclass.Categorizer, error) {
	rows, accounts, err := repositories.Spending().Rows(userID, from, to)
	if err != nil {
		return nil, 0, bankclass.Categorizer{}, err
	}
	categories, err := repositories.Spending().ListCategories(userID)
	if err != nil {
		return nil, 0, bankclass.Categorizer{}, err
	}
	rules, err := repositories.Spending().ListRules(userID)
	if err != nil {
		return nil, 0, bankclass.Categorizer{}, err
	}
	brokers, err := repositories.Spending().InvestmentBrokers(userID)
	return rows, accounts, bankclass.NewCategorizer(categories, rules, brokers), err
}

// spendingAmount returns what a bank transaction costs (negative: money in). ok is false for the operations which are
// not payments: internal transfers, purchases and sales.
func spendingAmount(row models.TransactionStatsRow) (amount decimal.Decimal, ok bool) {
	amount = row.Price.Abs()
	switch row.Type {
	case models.WITHDRAWAL:
	case models.DEPOSIT, models.INTEREST, models.DIVIDEND:
		amount = amount.Neg()
	case models.FEE:
		if amount.IsZero() {
			amount = row.Fee.Abs()
		}
		return amount, true
	default:
		return decimal.Zero, false
	}
	if row.Fee.IsPositive() && (row.FeeCurrency == "" || row.FeeCurrency == row.Currency) {
		amount = amount.Add(row.Fee)
	}
	return amount, true
}

// spendingCounted tells whether a payment is part of the spending: money in only when it has a category of the spending
// (a refund, deducted from it), and nothing of the investments nor of the income
func spendingCounted(row models.TransactionStatsRow, category uuid.NullUUID, c bankclass.Categorizer) bool {
	return !c.IsInvestment(category) && !c.IsIncome(category) && (row.Type == models.WITHDRAWAL || row.Type == models.FEE || category.Valid)
}

// paymentsByCategory returns the payments of any date in one of the categories (never nil). models.SpendingUncategorized
// stands for those counted as spending without category. The categories are computed (rules, merchant codes...), not
// stored: the database alone cannot tell.
func paymentsByCategory(userID uuid.UUID, categories []string) ([]uuid.UUID, error) {
	wanted := map[uuid.NullUUID]bool{}
	for _, value := range categories {
		if value == models.SpendingUncategorized {
			wanted[uuid.NullUUID{}] = true
			continue
		}
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, models.ErrSpendingCategoryInvalid
		}
		wanted[uuid.NullUUID{UUID: id, Valid: true}] = true
	}
	rows, _, categorizer, err := spendingRows(userID, time.Time{}, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
	ids := []uuid.UUID{}
	for _, row := range rows {
		category := categorizer.Category(row)
		if _, ok := spendingAmount(row); ok && wanted[category] && (category.Valid || spendingCounted(row, category, categorizer)) {
			ids = append(ids, row.ID)
		}
	}
	return ids, err
}

// setSpendingCategories fills the category of the payments of the bank accounts
func setSpendingCategories(userID uuid.UUID, transactions []models.Transaction) error {
	var from, to time.Time
	payments := map[uuid.UUID]*models.Transaction{}
	for i := range transactions {
		t := &transactions[i]
		if t.Account.Type != models.AccountTypeBank {
			continue
		}
		if len(payments) == 0 || t.Date.Before(from) {
			from = t.Date
		}
		if t.Date.After(to) {
			to = t.Date
		}
		payments[t.ID] = t
	}
	if len(payments) == 0 {
		return nil
	}
	rows, _, categorizer, err := spendingRows(userID, from, to.Add(time.Second))
	for _, row := range rows {
		category := categorizer.Category(row)
		if _, ok := spendingAmount(row); ok && category.Valid && payments[row.ID] != nil {
			payments[row.ID].SpendingCategoryID = &category.UUID
		}
	}
	return err
}

// GetSpending implements the GetSpending RPC method: monthly spending per category of the bank accounts
func (s *Service) GetSpending(ctx context.Context, req *transactionpb.GetSpendingRequest) (*transactionpb.GetSpendingResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	first, end, count, err := spendingPeriod(req.GetMonth(), int(req.GetMonths()), spendingDefaultMonths)
	if err != nil {
		return nil, spendingError(err)
	}
	spending, fingerprints, err := loadSpending(ctx, userID, first, count, models.NormalizeCurrency(req.GetCurrency()))
	if err != nil {
		return nil, spendingError(err)
	}
	if spending.Checks, err = repositories.Spending().Checks(userID, first, end); err != nil {
		return nil, spendingError(err)
	}
	for i, check := range spending.Checks {
		spending.Checks[i].Changed = check.Fingerprint != fingerprints[check.Month]
	}
	if spending.FirstYear, err = repositories.Spending().FirstYear(userID); err != nil {
		return nil, spendingError(err)
	}
	return mappers.SpendingToProto(spending), nil
}

// loadSpending computes the spending of a user over count months from first, converted into the currency (empty: the
// most used one, without conversion), and the fingerprints of its months
func loadSpending(ctx context.Context, userID uuid.UUID, first time.Time, count int, currency string) (models.Spending, map[string]string, error) {
	rows, accounts, categorizer, err := spendingRows(userID, first, first.AddDate(0, count, 0))
	if err != nil {
		return models.Spending{}, nil, err
	}
	fingerprints := spendingFingerprints(rows, categorizer)
	var conversion statsConversion
	if currency != "" {
		rows, conversion = ConvertStatsRows(ctx, rows, currency, fx.S())
	}
	spending := ComputeSpending(rows, categorizer, first, count, currency)
	spending.AccountCount = accounts
	spending.Converted = conversion.converted
	spending.MissingRateCount = conversion.missing
	return spending, fingerprints, nil
}

// spendingFingerprints sums up the payments and the categories of each month: any change gives another value. A month
// without payment is absent.
func spendingFingerprints(rows []models.TransactionStatsRow, categorizer bankclass.Categorizer) map[string]string {
	hashes := map[string]hash.Hash{}
	for _, row := range rows {
		month := row.Date.UTC().Format(monthLayout)
		if hashes[month] == nil {
			hashes[month] = sha256.New()
		}
		_, _ = fmt.Fprintln(hashes[month], row.ID, row.Date.UTC().Format(time.DateOnly), row.Type, row.Price, row.Currency, row.Fee, row.FeeCurrency,
			categorizer.Category(row).UUID)
	}
	fingerprints := make(map[string]string, len(hashes))
	for month, h := range hashes {
		fingerprints[month] = hex.EncodeToString(h.Sum(nil))
	}
	return fingerprints
}

// SetSpendingChecks implements the SetSpendingChecks RPC method: marks the months of a period as checked, or not. The
// months to come are left out.
func (s *Service) SetSpendingChecks(_ context.Context, req *transactionpb.SetSpendingChecksRequest) (*transactionpb.SetSpendingChecksResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	first, end, _, err := spendingPeriod(req.GetMonth(), int(req.GetMonths()), 1)
	if err != nil {
		return nil, spendingError(err)
	}
	if !req.GetChecked() {
		if err = repositories.Spending().DeleteChecks(userID, first, end); err != nil {
			return nil, spendingError(err)
		}
		return &transactionpb.SetSpendingChecksResponse{}, nil
	}
	if next := monthStart(time.Now()).AddDate(0, 1, 0); end.After(next) {
		end = next
	}
	if !first.Before(end) {
		return nil, spendingError(models.ErrSpendingPeriodInvalid)
	}
	rows, _, categorizer, err := spendingRows(userID, first, end)
	if err != nil {
		return nil, spendingError(err)
	}
	fingerprints := spendingFingerprints(rows, categorizer)
	var checks []models.SpendingCheck
	for month := first; month.Before(end); month = month.AddDate(0, 1, 0) {
		key := month.Format(monthLayout)
		checks = append(checks, models.SpendingCheck{Month: key, Fingerprint: fingerprints[key]})
	}
	if err = repositories.Spending().SaveChecks(userID, checks); err != nil {
		return nil, spendingError(err)
	}
	return &transactionpb.SetSpendingChecksResponse{}, nil
}

// ComputeSpending aggregates the payments per category and month, over count months from first. Only the rows in the
// currency are used (empty: the most used one). The categories are sorted by their amount of the last month.
func ComputeSpending(rows []models.TransactionStatsRow, categorizer bankclass.Categorizer, first time.Time, count int, currency string) models.Spending {
	currency, _ = selectStatsCurrency(rows, currency)
	index := map[string]int{}
	result := models.Spending{Currency: currency, Months: make([]string, count)}
	for i := range result.Months {
		result.Months[i] = first.AddDate(0, i, 0).Format(monthLayout)
		index[result.Months[i]] = i
	}

	totals, income, invested := make([]decimal.Decimal, count), make([]decimal.Decimal, count), make([]decimal.Decimal, count)
	perCategory, perIncome := map[uuid.NullUUID][]decimal.Decimal{}, map[uuid.NullUUID][]decimal.Decimal{}
	add := func(to map[uuid.NullUUID][]decimal.Decimal, category uuid.NullUUID, month int, amount decimal.Decimal) {
		if to[category] == nil {
			to[category] = make([]decimal.Decimal, count)
		}
		to[category][month] = to[category][month].Add(amount)
	}
	for _, row := range rows {
		amount, ok := spendingAmount(row)
		month, inPeriod := index[row.Date.UTC().Format(monthLayout)]
		category := categorizer.Category(row)
		if !ok || !inPeriod || row.Currency != currency {
			continue
		}
		if categorizer.IsInvestment(category) {
			invested[month] = invested[month].Add(amount)
			continue
		}
		if !spendingCounted(row, category, categorizer) {
			income[month] = income[month].Sub(amount)
			add(perIncome, category, month, amount.Neg())
			continue
		}
		add(perCategory, category, month, amount)
		totals[month] = totals[month].Add(amount)
	}

	result.Categories, result.IncomeCategories = categoryTotals(perCategory, count), categoryTotals(perIncome, count)
	result.Totals, result.Income, result.Invested = moneyList(totals), moneyList(income), moneyList(invested)
	return result
}

func moneyList(values []decimal.Decimal) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = money(v)
	}
	return out
}

// categoryTotals lists the count amounts of each category, the biggest one of the last month first (never nil)
func categoryTotals(amounts map[uuid.NullUUID][]decimal.Decimal, count int) []models.SpendingCategoryTotal {
	keys := make([]uuid.NullUUID, 0, len(amounts))
	for key := range amounts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := amounts[keys[i]][count-1], amounts[keys[j]][count-1]
		if !a.Equal(b) {
			return a.GreaterThan(b)
		}
		return keys[i].UUID.String() < keys[j].UUID.String()
	})
	totals := make([]models.SpendingCategoryTotal, len(keys))
	for i, key := range keys {
		totals[i].Amounts = moneyList(amounts[key])
		if key.Valid {
			totals[i].CategoryID = &key.UUID
		}
	}
	return totals
}

// ListSpendingPayments implements the ListSpendingPayments RPC method: the payments of a period, the latest first
func (s *Service) ListSpendingPayments(ctx context.Context, req *transactionpb.ListSpendingPaymentsRequest) (*transactionpb.ListSpendingPaymentsResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	first, end, _, err := spendingPeriod(req.GetMonth(), int(req.GetMonths()), 1)
	if err != nil {
		return nil, spendingError(err)
	}
	rows, _, categorizer, err := spendingRows(userID, first, end)
	if err != nil {
		return nil, spendingError(err)
	}
	converted := map[uuid.UUID]string{}
	if currency := models.NormalizeCurrency(req.GetCurrency()); currency != "" {
		inCurrency, _ := ConvertStatsRows(ctx, rows, currency, fx.S())
		for _, row := range inCurrency {
			amount, _ := spendingAmount(row)
			converted[row.ID] = money(amount)
		}
	}
	response := &transactionpb.ListSpendingPaymentsResponse{}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		amount, ok := spendingAmount(row)
		if !ok {
			continue
		}
		category := categorizer.Category(row)
		payment := models.SpendingPayment{ID: row.ID, Date: row.Date, AccountID: row.AccountID, AccountName: row.AccountName, Counterparty: row.Counterparty,
			Description: row.Description, Amount: money(amount), Currency: row.Currency, Converted: converted[row.ID], Manual: row.CategoryID.Valid,
			Counted: spendingCounted(row, category, categorizer)}
		if category.Valid {
			payment.CategoryID = &category.UUID
		}
		response.Payments = append(response.Payments, mappers.SpendingPaymentToProto(payment))
	}
	return response, nil
}

// SetPaymentCategory implements the SetPaymentCategory RPC method (empty category: back to the automatic one)
func (s *Service) SetPaymentCategory(_ context.Context, req *transactionpb.SetPaymentCategoryRequest) (*transactionpb.SetPaymentCategoryResponse, error) {
	userID, transactionID, err := parseSpendingIDs(req.GetUserId(), req.GetTransactionId(), models.ErrSpendingCategoryNotFound)
	if err != nil {
		return nil, spendingError(err)
	}
	categoryID := uuid.Nil
	if req.GetCategoryId() != "" {
		if categoryID, err = uuid.Parse(req.GetCategoryId()); err != nil {
			return nil, spendingError(models.ErrSpendingCategoryInvalid)
		}
	}
	if err = repositories.Spending().SetPaymentCategory(userID, transactionID, categoryID); err != nil {
		return nil, spendingError(err)
	}
	return &transactionpb.SetPaymentCategoryResponse{}, nil
}

// ListPaymentCategories implements the ListPaymentCategories RPC method.
func (s *Service) ListPaymentCategories(_ context.Context, req *transactionpb.ListPaymentCategoriesRequest) (*transactionpb.ListPaymentCategoriesResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	categories, err := repositories.Spending().PaymentCategories(userID)
	if err != nil {
		return nil, spendingError(err)
	}
	response := &transactionpb.ListPaymentCategoriesResponse{Categories: make(map[string]string, len(categories))}
	for transactionID, categoryID := range categories {
		response.Categories[transactionID.String()] = categoryID.String()
	}
	return response, nil
}

// ListSpendingCategories implements the ListSpendingCategories RPC method.
func (s *Service) ListSpendingCategories(_ context.Context, req *transactionpb.ListSpendingCategoriesRequest) (*transactionpb.ListSpendingCategoriesResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	categories, err := repositories.Spending().ListCategories(userID)
	if err != nil {
		return nil, spendingError(err)
	}
	response := &transactionpb.ListSpendingCategoriesResponse{}
	for _, c := range categories {
		response.Categories = append(response.Categories, mappers.SpendingCategoryToProto(c))
	}
	return response, nil
}

// CreateSpendingCategory implements the CreateSpendingCategory RPC method.
func (s *Service) CreateSpendingCategory(_ context.Context, req *transactionpb.CreateSpendingCategoryRequest) (*transactionpb.SpendingCategory, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	name, err := models.NormalizeSpendingName(req.GetName())
	if err != nil {
		return nil, spendingError(err)
	}
	icon, err := models.NormalizeSpendingIcon(req.GetIcon())
	if err != nil {
		return nil, spendingError(err)
	}
	category, err := repositories.Spending().CreateCategory(userID, name, icon, req.GetIncome())
	if err != nil {
		return nil, spendingError(err)
	}
	return mappers.SpendingCategoryToProto(category), nil
}

// UpdateSpendingCategory implements the UpdateSpendingCategory RPC method.
func (s *Service) UpdateSpendingCategory(_ context.Context, req *transactionpb.UpdateSpendingCategoryRequest) (*transactionpb.SpendingCategory, error) {
	userID, categoryID, err := parseSpendingIDs(req.GetUserId(), req.GetId(), models.ErrSpendingCategoryNotFound)
	if err != nil {
		return nil, spendingError(err)
	}
	name := req.GetName()
	if name != "" { // empty: back to the name of the default category
		if name, err = models.NormalizeSpendingName(name); err != nil {
			return nil, spendingError(err)
		}
	}
	icon, err := models.NormalizeSpendingIcon(req.GetIcon())
	if err != nil {
		return nil, spendingError(err)
	}
	category, err := repositories.Spending().UpdateCategory(userID, categoryID, name, icon)
	if err != nil {
		return nil, spendingError(err)
	}
	return mappers.SpendingCategoryToProto(category), nil
}

// SetSpendingBudgets implements the SetSpendingBudgets RPC method (empty amount: no budget): it replaces the history of the
// category, whose budgets all start in a month which started
func (s *Service) SetSpendingBudgets(_ context.Context, req *transactionpb.SetSpendingBudgetsRequest) (*transactionpb.SpendingCategory, error) {
	userID, categoryID, err := parseSpendingIDs(req.GetUserId(), req.GetId(), models.ErrSpendingCategoryNotFound)
	if err != nil {
		return nil, spendingError(err)
	}
	now := time.Now()
	budgets := make(map[time.Time]decimal.NullDecimal, len(req.GetBudgets()))
	for _, b := range req.GetBudgets() {
		amount, err := models.ParseSpendingBudget(b.GetAmount())
		if err != nil {
			return nil, spendingError(err)
		}
		month, err := spendingMonth(b.GetMonth(), now)
		if _, twice := budgets[month]; err == nil && (twice || month.After(now) || month.Year() < 1970) {
			err = models.ErrSpendingPeriodInvalid
		}
		if err != nil {
			return nil, spendingError(err)
		}
		budgets[month] = amount
	}
	category, err := repositories.Spending().SetBudgets(userID, categoryID, budgets)
	if err != nil {
		return nil, spendingError(err)
	}
	return mappers.SpendingCategoryToProto(category), nil
}

// DeleteSpendingCategory implements the DeleteSpendingCategory RPC method.
func (s *Service) DeleteSpendingCategory(_ context.Context, req *transactionpb.DeleteSpendingCategoryRequest) (*transactionpb.DeleteSpendingCategoryResponse, error) {
	userID, categoryID, err := parseSpendingIDs(req.GetUserId(), req.GetId(), models.ErrSpendingCategoryNotFound)
	if err == nil {
		err = repositories.Spending().DeleteCategory(userID, categoryID)
	}
	if err != nil {
		return nil, spendingError(err)
	}
	return &transactionpb.DeleteSpendingCategoryResponse{}, nil
}

// ListSpendingRules implements the ListSpendingRules RPC method.
func (s *Service) ListSpendingRules(_ context.Context, req *transactionpb.ListSpendingRulesRequest) (*transactionpb.ListSpendingRulesResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	rules, err := repositories.Spending().ListRules(userID)
	if err != nil {
		return nil, spendingError(err)
	}
	response := &transactionpb.ListSpendingRulesResponse{}
	for _, r := range rules {
		response.Rules = append(response.Rules, mappers.SpendingRuleToProto(r))
	}
	return response, nil
}

// CreateSpendingRule implements the CreateSpendingRule RPC method.
func (s *Service) CreateSpendingRule(_ context.Context, req *transactionpb.CreateSpendingRuleRequest) (*transactionpb.SpendingRule, error) {
	userID, categoryID, err := parseSpendingIDs(req.GetUserId(), req.GetCategoryId(), models.ErrSpendingCategoryInvalid)
	if err != nil {
		return nil, spendingError(err)
	}
	pattern, err := models.NormalizeSpendingPattern(req.GetPattern())
	if err != nil {
		return nil, spendingError(err)
	}
	rule, err := repositories.Spending().CreateRule(userID, pattern, categoryID)
	if err != nil {
		return nil, spendingError(err)
	}
	return mappers.SpendingRuleToProto(rule), nil
}

// UpdateSpendingRule implements the UpdateSpendingRule RPC method.
func (s *Service) UpdateSpendingRule(_ context.Context, req *transactionpb.UpdateSpendingRuleRequest) (*transactionpb.SpendingRule, error) {
	userID, ruleID, err := parseSpendingIDs(req.GetUserId(), req.GetId(), models.ErrSpendingRuleNotFound)
	if err != nil {
		return nil, spendingError(err)
	}
	categoryID, err := uuid.Parse(req.GetCategoryId())
	if err != nil {
		return nil, spendingError(models.ErrSpendingCategoryInvalid)
	}
	pattern, err := models.NormalizeSpendingPattern(req.GetPattern())
	if err != nil {
		return nil, spendingError(err)
	}
	rule, err := repositories.Spending().UpdateRule(userID, ruleID, pattern, categoryID)
	if err != nil {
		return nil, spendingError(err)
	}
	return mappers.SpendingRuleToProto(rule), nil
}

// DeleteSpendingRule implements the DeleteSpendingRule RPC method.
func (s *Service) DeleteSpendingRule(_ context.Context, req *transactionpb.DeleteSpendingRuleRequest) (*transactionpb.DeleteSpendingRuleResponse, error) {
	userID, ruleID, err := parseSpendingIDs(req.GetUserId(), req.GetId(), models.ErrSpendingRuleNotFound)
	if err == nil {
		err = repositories.Spending().DeleteRule(userID, ruleID)
	}
	if err != nil {
		return nil, spendingError(err)
	}
	return &transactionpb.DeleteSpendingRuleResponse{}, nil
}
