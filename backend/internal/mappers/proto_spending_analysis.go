package mappers

import (
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/models"
)

// SpendingAnalysisToProto converts a models.SpendingAnalysis to a GetSpendingAnalysisResponse
func SpendingAnalysisToProto(a models.SpendingAnalysis) *transactionpb.GetSpendingAnalysisResponse {
	response := &transactionpb.GetSpendingAnalysisResponse{Currency: a.Currency, Choices: a.Choices}
	for _, r := range a.Recurring {
		response.Recurring = append(response.Recurring, &transactionpb.RecurringPayment{Payee: r.Payee, Name: r.Name, CategoryId: uuidPtrToString(r.CategoryID),
			Period: r.Period, Amount: r.Amount, PreviousAmount: r.PreviousAmount, FirstDate: r.FirstDate, LastDate: r.LastDate, NextDate: r.NextDate,
			State: r.State, Manual: r.Manual, TransactionId: r.TransactionID.String()})
	}
	for _, p := range a.Payees {
		response.Payees = append(response.Payees, &transactionpb.SpendingPayee{Payee: p.Payee, Name: p.Name})
	}
	if f := a.Forecast; f != nil {
		response.Forecast = &transactionpb.SpendingForecast{Month: f.Month, Spent: f.Spent, Recurring: f.Recurring, Usual: f.Usual, Total: f.Total,
			Average: f.Average, Months: f.Months, DaysLeft: f.DaysLeft}
		for _, b := range f.Budgets {
			response.Forecast.Budgets = append(response.Forecast.Budgets, &transactionpb.SpendingBudgetForecast{CategoryId: b.CategoryID.String(),
				Budget: b.Budget, Spent: b.Spent, Total: b.Total, OverOn: b.OverOn})
		}
	}
	return response
}

// SpendingAnalysisFromProto converts a GetSpendingAnalysisResponse to a models.SpendingAnalysis
func SpendingAnalysisFromProto(a *transactionpb.GetSpendingAnalysisResponse) models.SpendingAnalysis {
	analysis := models.SpendingAnalysis{Currency: a.GetCurrency(), Recurring: []models.RecurringPayment{}, Payees: []models.SpendingPayee{}, Choices: a.GetChoices()}
	if analysis.Choices == nil {
		analysis.Choices = map[string]string{}
	}
	for _, r := range a.GetRecurring() {
		analysis.Recurring = append(analysis.Recurring, models.RecurringPayment{Payee: r.GetPayee(), Name: r.GetName(), CategoryID: uuidPtrFromString(r.CategoryId),
			Period: r.GetPeriod(), Amount: r.GetAmount(), PreviousAmount: r.GetPreviousAmount(), FirstDate: r.GetFirstDate(), LastDate: r.GetLastDate(),
			NextDate: r.GetNextDate(), State: r.GetState(), Manual: r.GetManual(), TransactionID: parseUUIDOrNil(r.GetTransactionId())})
	}
	for _, p := range a.GetPayees() {
		analysis.Payees = append(analysis.Payees, models.SpendingPayee{Payee: p.GetPayee(), Name: p.GetName()})
	}
	if f := a.GetForecast(); f != nil {
		analysis.Forecast = &models.SpendingForecast{Month: f.GetMonth(), Spent: f.GetSpent(), Recurring: f.GetRecurring(), Usual: f.GetUsual(), Total: f.GetTotal(),
			Average: f.GetAverage(), Months: f.GetMonths(), DaysLeft: f.GetDaysLeft(), Budgets: []models.SpendingBudgetForecast{}}
		for _, b := range f.GetBudgets() {
			analysis.Forecast.Budgets = append(analysis.Forecast.Budgets, models.SpendingBudgetForecast{CategoryID: parseUUIDOrNil(b.GetCategoryId()),
				Budget: b.GetBudget(), Spent: b.GetSpent(), Total: b.GetTotal(), OverOn: b.GetOverOn()})
		}
	}
	return analysis
}
