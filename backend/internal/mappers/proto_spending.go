package mappers

import (
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// SpendingCategoryToProto converts a models.SpendingCategory to a transactionpb.SpendingCategory
func SpendingCategoryToProto(c models.SpendingCategory) *transactionpb.SpendingCategory {
	return &transactionpb.SpendingCategory{Id: c.ID.String(), Key: c.Key, Name: c.Name, Icon: c.Icon, Budget: c.Budget, Income: c.Income, Budgets: SpendingBudgetsToProto(c.Budgets)}
}

// SpendingBudgetsToProto converts the budgets of a category
func SpendingBudgetsToProto(budgets []models.SpendingBudget) []*transactionpb.SpendingBudget {
	var out []*transactionpb.SpendingBudget
	for _, b := range budgets {
		out = append(out, &transactionpb.SpendingBudget{Month: b.Month, Amount: b.Amount})
	}
	return out
}

// SpendingCategoryFromProto converts a transactionpb.SpendingCategory to a models.SpendingCategory
func SpendingCategoryFromProto(c *transactionpb.SpendingCategory) models.SpendingCategory {
	category := models.SpendingCategory{ID: parseUUIDOrNil(c.GetId()), Key: c.GetKey(), Name: c.GetName(), Icon: c.GetIcon(), Budget: c.GetBudget(), Income: c.GetIncome()}
	for _, b := range c.GetBudgets() {
		category.Budgets = append(category.Budgets, models.SpendingBudget{Month: b.GetMonth(), Amount: b.GetAmount()})
	}
	return category
}

// SpendingRuleToProto converts a models.SpendingRule to a transactionpb.SpendingRule
func SpendingRuleToProto(r models.SpendingRule) *transactionpb.SpendingRule {
	return &transactionpb.SpendingRule{Id: r.ID.String(), Pattern: r.Pattern, CategoryId: r.CategoryID.String()}
}

// SpendingRuleFromProto converts a transactionpb.SpendingRule to a models.SpendingRule
func SpendingRuleFromProto(r *transactionpb.SpendingRule) models.SpendingRule {
	return models.SpendingRule{ID: parseUUIDOrNil(r.GetId()), Pattern: r.GetPattern(), CategoryID: parseUUIDOrNil(r.GetCategoryId())}
}

// SpendingToProto converts a models.Spending to a GetSpendingResponse
func SpendingToProto(s models.Spending) *transactionpb.GetSpendingResponse {
	response := &transactionpb.GetSpendingResponse{Currency: s.Currency, Months: s.Months, Totals: s.Totals,
		AccountCount: s.AccountCount, Converted: s.Converted, MissingRateCount: s.MissingRateCount, FirstYear: s.FirstYear,
		Income: s.Income, Invested: s.Invested}
	for _, c := range s.Checks {
		response.Checks = append(response.Checks, &transactionpb.SpendingCheck{Month: c.Month, CheckedAt: timestamppb.New(c.CheckedAt), Changed: c.Changed})
	}
	totals := func(categories []models.SpendingCategoryTotal) (out []*transactionpb.SpendingCategoryTotal) {
		for _, c := range categories {
			out = append(out, &transactionpb.SpendingCategoryTotal{CategoryId: uuidPtrToString(c.CategoryID), Amounts: c.Amounts})
		}
		return out
	}
	response.Categories, response.IncomeCategories = totals(s.Categories), totals(s.IncomeCategories)
	return response
}

// SpendingFromProto converts a GetSpendingResponse to a models.Spending
func SpendingFromProto(s *transactionpb.GetSpendingResponse) models.Spending {
	spending := models.Spending{Currency: s.GetCurrency(), Months: s.GetMonths(), Totals: s.GetTotals(),
		AccountCount: s.GetAccountCount(), Converted: s.GetConverted(), MissingRateCount: s.GetMissingRateCount(), FirstYear: s.GetFirstYear(),
		Income: s.GetIncome(), Invested: s.GetInvested(), Checks: make([]models.SpendingCheck, 0, len(s.GetChecks()))}
	for _, c := range s.GetChecks() {
		spending.Checks = append(spending.Checks, models.SpendingCheck{Month: c.GetMonth(), CheckedAt: timeFromProto(c.GetCheckedAt()), Changed: c.GetChanged()})
	}
	totals := func(categories []*transactionpb.SpendingCategoryTotal) []models.SpendingCategoryTotal {
		out := make([]models.SpendingCategoryTotal, 0, len(categories))
		for _, c := range categories {
			out = append(out, models.SpendingCategoryTotal{CategoryID: uuidPtrFromString(c.CategoryId), Amounts: c.GetAmounts()})
		}
		return out
	}
	spending.Categories, spending.IncomeCategories = totals(s.GetCategories()), totals(s.GetIncomeCategories())
	return spending
}

// SpendingPaymentToProto converts a models.SpendingPayment to a transactionpb.SpendingPayment
func SpendingPaymentToProto(p models.SpendingPayment) *transactionpb.SpendingPayment {
	return &transactionpb.SpendingPayment{Id: p.ID.String(), Date: timestamppb.New(p.Date), AccountId: p.AccountID.String(), AccountName: p.AccountName,
		Counterparty: p.Counterparty, Description: p.Description, Amount: p.Amount, Currency: p.Currency,
		CategoryId: uuidPtrToString(p.CategoryID), Manual: p.Manual, Counted: p.Counted, Converted: p.Converted}
}

// SpendingPaymentFromProto converts a transactionpb.SpendingPayment to a models.SpendingPayment
func SpendingPaymentFromProto(p *transactionpb.SpendingPayment) models.SpendingPayment {
	return models.SpendingPayment{ID: parseUUIDOrNil(p.GetId()), Date: timeFromProto(p.GetDate()),
		AccountID: parseUUIDOrNil(p.GetAccountId()), AccountName: p.GetAccountName(),
		Counterparty: p.GetCounterparty(), Description: p.GetDescription(), Amount: p.GetAmount(), Currency: p.GetCurrency(),
		CategoryID: uuidPtrFromString(p.CategoryId), Manual: p.GetManual(), Counted: p.GetCounted(), Converted: p.GetConverted()}
}
