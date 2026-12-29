package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers/render"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// SpendingCategoryInput is the body of CreateSpendingCategory and UpdateSpendingCategory
type SpendingCategoryInput struct {
	// Name is the name of the category (max 60 characters; empty in an update: back to the name of the default category)
	Name string `json:"name" example:"Pets"`
	// Icon is an emoji, or a PNG, JPEG or WebP image of 40 KB maximum as a base64 data URL (empty: the default icon)
	Icon string `json:"icon" example:"🐾"`
	// Income creates a category of the income instead of the spending (ignored in an update: it never changes)
	Income bool `json:"income"`
}

// SpendingRuleInput is the body of CreateSpendingRule and UpdateSpendingRule
type SpendingRuleInput struct {
	// Pattern is the text the counterparty contains (max 100 characters; case and accents are ignored)
	Pattern    string `json:"pattern" example:"supermarket"`
	CategoryID string `json:"category_id"`
}

// PaymentCategoryInput is the body of SetPaymentCategory
type PaymentCategoryInput struct {
	// CategoryID is the chosen category; empty goes back to the automatic one
	CategoryID string `json:"category_id"`
}

// SpendingChecksInput is the body of SetSpendingChecks
type SpendingChecksInput struct {
	// Month is the last month of the period (default: the current one)
	Month string `json:"month" example:"2026-12"`
	// Months is the number of months (1 to 240, default 1)
	Months  int32 `json:"months" example:"1"`
	Checked bool  `json:"checked"`
}

// RecurringPayeeInput is the body of SetRecurringPayee
type RecurringPayeeInput struct {
	// Payee is the one of a recurring payment, or of the list of payees
	Payee string `json:"payee" example:"city gym"`
	// Choice is "none" (not recurring), "auto" (recurring, with the closest period), or the period: 1w, 2w, 1m, 2m, 3m,
	// 6m, 12m. Empty goes back to the detection.
	Choice string `json:"choice" example:"3m"`
}

// spendingRequest reads the user and, when the route has one, the id of a spending request
func spendingRequest(w http.ResponseWriter, r *http.Request, withID bool) (userID string, id uuid.UUID, ok bool) {
	if userID, ok = U().GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return "", uuid.Nil, false
	}
	if withID {
		id, ok = U().ParseParamUUID(w, r, "id")
	}
	return userID, id, ok
}

// spendingFailed renders the error of a spending request
func spendingFailed(w http.ResponseWriter, r *http.Request, err error) {
	zap.L().Warn("Spending", zap.String("path", r.URL.Path), zap.Error(err))
	render.ErrorCodesCodeToHttpCode(w, r, err)
}

// spendingPeriod reads the period of a spending request: its last month and its number of months (0: default)
func spendingPeriod(w http.ResponseWriter, r *http.Request) (month string, months int32, ok bool) {
	query := r.URL.Query()
	if value := query.Get("months"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil || parsed < 1 {
			render.BadRequest(w, r, models.ErrSpendingPeriodInvalid)
			return "", 0, false
		}
		months = int32(parsed)
	}
	return strings.TrimSpace(query.Get("month")), months, true
}

// GetSpending godoc
//
// @Id 				GetSpending
//
// @Summary 		Monthly spending per category
// @Description 	Spending of the bank accounts of the user, per category and month (the last month of the view and the
// @Description 	ones before it). Internal transfers, investments and income are left out; money in with a category of the
// @Description 	spending (a card refund) is deducted from it. Amounts are converted into the analysis currency of the user at the
// @Description 	daily exchange rate; payments without rate are left out (missing_rate_count).
// @Description 	income is the rest of the money in, by category in income_categories (null: other income); invested is what went to the investments, less what came back.
// @Description 	checks lists the months checked with SetSpendingChecks, changed telling that they are different since.
// @Description 	account_count is 0 when no bank account is linked.
// @Tags 			Spending
// @Produce 		json
// @Param 			month 	query 	string 	false 	"last month of the view (YYYY-MM, default: the current one)"
// @Param 			months 	query 	int 	false 	"number of months (1 to 240, default 6)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Spending 		"Spending"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-period-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending [get]
func GetSpending(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	month, months, ok := spendingPeriod(w, r)
	if !ok {
		return
	}
	response, err := clients.C().Transaction().GetSpending(r.Context(), &transactionpb.GetSpendingRequest{
		UserId: userID, Month: month, Months: months, Currency: analysisCurrency(r, userID),
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingFromProto(response))
}

// GetSpendingAnalysis godoc
//
// @Id 				GetSpendingAnalysis
//
// @Summary 		Recurring payments and forecast of the current month
// @Description 	recurring lists the payments of the bank accounts coming back every 1 or 2 weeks, or 1, 2, 3, 6 or 12 months, found in the
// @Description 	last 25 months or picked with SetRecurringPayee. forecast is what is spent this month, the recurring
// @Description 	payments still to come, and the usual spending of the last months for the days left.
// @Description 	Amounts are converted as in GetSpending.
// @Tags 			Spending
// @Produce 		json
// @Security 		Bearer
// @Success 		200 {object} 	models.SpendingAnalysis "Analysis"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/analysis [get]
func GetSpendingAnalysis(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	response, err := clients.C().Transaction().GetSpendingAnalysis(r.Context(), &transactionpb.GetSpendingAnalysisRequest{
		UserId: userID, Currency: analysisCurrency(r, userID),
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingAnalysisFromProto(response))
}

// SetRecurringPayee godoc
//
// @Id 				SetRecurringPayee
//
// @Summary 		Tell whether a payee is a recurring payment, and how often
// @Tags 			Spending
// @Accept 			json
// @Param 			choice body 	handlers.RecurringPayeeInput true "choice (json)"
// @Security 		Bearer
// @Success 		200 {string} 	string 					"OK"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-payee-invalid, spending-limit-exceeded)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/recurring [put]
func SetRecurringPayee(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	var input RecurringPayeeInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingPayeeInvalid)
		return
	}
	if _, err := clients.C().Transaction().SetRecurringPayee(r.Context(), &transactionpb.SetRecurringPayeeRequest{
		UserId: userID, Payee: input.Payee, Choice: input.Choice}); err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.OK(w, r)
}

// SetSpendingChecks godoc
//
// @Id 				SetSpendingChecks
//
// @Summary 		Mark months as checked, or not
// @Description 	A checked month is reported as changed (GetSpending) once its payments or their categories are different.
// @Description 	The months to come are left out.
// @Tags 			Spending
// @Accept 			json
// @Param 			checks body 	handlers.SpendingChecksInput true "period (json)"
// @Security 		Bearer
// @Success 		200 {string} 	string 					"Status OK"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-period-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/checks [put]
func SetSpendingChecks(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	var input SpendingChecksInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingPeriodInvalid)
		return
	}
	if _, err := clients.C().Transaction().SetSpendingChecks(r.Context(), &transactionpb.SetSpendingChecksRequest{
		UserId: userID, Month: input.Month, Months: input.Months, Checked: input.Checked,
	}); err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.OK(w, r)
}

// ListSpendingPayments godoc
//
// @Id 				ListSpendingPayments
//
// @Summary 		List the payments of a period with their category
// @Description 	Bank transactions of a period, the latest first, without the internal transfers. The category is the one
// @Description 	chosen by the user (manual), else the one of their rules, else the investments when a broker of the user
// @Description 	is named (unless they also have a bank account there), else the one of the merchant category code.
// @Description 	counted is false for what is not part of the spending (income, investments).
// @Tags 			Spending
// @Produce 		json
// @Param 			month 	query 	string 	false 	"last month of the period (YYYY-MM, default: the current one)"
// @Param 			months 	query 	int 	false 	"number of months (1 to 240, default 1)"
// @Security 		Bearer
// @Success 		200 {array} 	models.SpendingPayment 	"Payments"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-period-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/payments [get]
func ListSpendingPayments(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	month, months, ok := spendingPeriod(w, r)
	if !ok {
		return
	}
	response, err := clients.C().Transaction().ListSpendingPayments(r.Context(), &transactionpb.ListSpendingPaymentsRequest{
		UserId: userID, Month: month, Months: months, Currency: analysisCurrency(r, userID),
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	payments := make([]models.SpendingPayment, 0, len(response.GetPayments()))
	for _, p := range response.GetPayments() {
		payments = append(payments, mappers.SpendingPaymentFromProto(p))
	}
	render.JSON(w, r, payments)
}

// SetPaymentCategory godoc
//
// @Id 				SetPaymentCategory
//
// @Summary 		Choose the category of a payment
// @Description 	The choice is never overwritten by the rules nor by the synchronizations. An empty category goes back to
// @Description 	the automatic one.
// @Tags 			Spending
// @Accept 			json
// @Param 			id path 		string true 						"transaction ID"
// @Param 			category body 	handlers.PaymentCategoryInput true 	"category (json)"
// @Security 		Bearer
// @Success 		200 {string} 	string 					"Status OK"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-category-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/payments/{id}/category [put]
func SetPaymentCategory(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := spendingRequest(w, r, true)
	if !ok {
		return
	}
	var input PaymentCategoryInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingCategoryInvalid)
		return
	}
	if _, err := clients.C().Transaction().SetPaymentCategory(r.Context(), &transactionpb.SetPaymentCategoryRequest{
		UserId: userID, TransactionId: id.String(), CategoryId: input.CategoryID,
	}); err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.OK(w, r)
}

// ListSpendingCategories godoc
//
// @Id 				ListSpendingCategories
//
// @Summary 		List the categories of the spending and of the income
// @Description 	A default category has a key, and no name until the user renames it.
// @Tags 			Spending
// @Produce 		json
// @Security 		Bearer
// @Success 		200 {array} 	models.SpendingCategory "Categories"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/categories [get]
func ListSpendingCategories(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	response, err := clients.C().Transaction().ListSpendingCategories(r.Context(), &transactionpb.ListSpendingCategoriesRequest{UserId: userID})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	categories := make([]models.SpendingCategory, 0, len(response.GetCategories()))
	for _, c := range response.GetCategories() {
		categories = append(categories, mappers.SpendingCategoryFromProto(c))
	}
	render.JSON(w, r, categories)
}

// CreateSpendingCategory godoc
//
// @Id 				CreateSpendingCategory
//
// @Summary 		Create a category of the spending or of the income
// @Tags 			Spending
// @Accept 			json
// @Produce 		json
// @Param 			category body 	handlers.SpendingCategoryInput true "category (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.SpendingCategory "Category"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-name-invalid, spending-icon-invalid, spending-limit-exceeded)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		409 {object} 	render.ErrorResponse 	"Conflict (spending-category-exists)"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/categories [post]
func CreateSpendingCategory(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	var input SpendingCategoryInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingNameInvalid)
		return
	}
	category, err := clients.C().Transaction().CreateSpendingCategory(r.Context(), &transactionpb.CreateSpendingCategoryRequest{
		UserId: userID, Name: input.Name, Icon: input.Icon, Income: input.Income,
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingCategoryFromProto(category))
}

// UpdateSpendingCategory godoc
//
// @Id 				UpdateSpendingCategory
//
// @Summary 		Rename a spending category or change its icon
// @Tags 			Spending
// @Accept 			json
// @Produce 		json
// @Param 			id path 		string true 						"category ID"
// @Param 			category body 	handlers.SpendingCategoryInput true "category (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.SpendingCategory "Category"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-name-invalid, spending-icon-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found"
// @Failure 		409 {object} 	render.ErrorResponse 	"Conflict (spending-category-exists)"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/categories/{id} [put]
func UpdateSpendingCategory(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := spendingRequest(w, r, true)
	if !ok {
		return
	}
	var input SpendingCategoryInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingNameInvalid)
		return
	}
	category, err := clients.C().Transaction().UpdateSpendingCategory(r.Context(), &transactionpb.UpdateSpendingCategoryRequest{
		UserId: userID, Id: id.String(), Name: input.Name, Icon: input.Icon,
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingCategoryFromProto(category))
}

// SetSpendingBudgets godoc
//
// @Id 				SetSpendingBudgets
//
// @Summary 		Replace the monthly budgets of a spending category
// @Description 	In the analysis currency of the user, past budgets included: each one applies from its month (YYYY-MM, at the latest
// @Description 	the current one) until the next one, and an empty amount means no budget from this month. An alert_budget
// @Description 	notification is sent once per month when 80 % then 100 % of the current one is spent.
// @Tags 			Spending
// @Accept 			json
// @Produce 		json
// @Param 			id path 		string true 						"category ID"
// @Param 			budgets body 	[]models.SpendingBudget true 		"budgets (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.SpendingCategory "Category"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-budget-invalid, spending-period-invalid: also for a month listed twice)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/categories/{id}/budgets [put]
func SetSpendingBudgets(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := spendingRequest(w, r, true)
	if !ok {
		return
	}
	var input []models.SpendingBudget
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingBudgetInvalid)
		return
	}
	category, err := clients.C().Transaction().SetSpendingBudgets(r.Context(), &transactionpb.SetSpendingBudgetsRequest{
		UserId: userID, Id: id.String(), Budgets: mappers.SpendingBudgetsToProto(input),
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingCategoryFromProto(category))
}

// DeleteSpendingCategory godoc
//
// @Id 				DeleteSpendingCategory
//
// @Summary 		Delete a spending category
// @Description 	Its rules are deleted and its payments go back to their automatic category. The investments cannot be deleted.
// @Tags 			Spending
// @Param 			id path 		string true 			"category ID"
// @Security 		Bearer
// @Success 		200 {string} 	string 					"Status OK"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-category-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/categories/{id} [delete]
func DeleteSpendingCategory(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := spendingRequest(w, r, true)
	if !ok {
		return
	}
	if _, err := clients.C().Transaction().DeleteSpendingCategory(r.Context(), &transactionpb.DeleteSpendingCategoryRequest{
		UserId: userID, Id: id.String(),
	}); err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.OK(w, r)
}

// ListSpendingRules godoc
//
// @Id 				ListSpendingRules
//
// @Summary 		List the spending rules
// @Tags 			Spending
// @Produce 		json
// @Security 		Bearer
// @Success 		200 {array} 	models.SpendingRule 	"Rules"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/rules [get]
func ListSpendingRules(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	response, err := clients.C().Transaction().ListSpendingRules(r.Context(), &transactionpb.ListSpendingRulesRequest{UserId: userID})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	rules := make([]models.SpendingRule, 0, len(response.GetRules()))
	for _, rule := range response.GetRules() {
		rules = append(rules, mappers.SpendingRuleFromProto(rule))
	}
	render.JSON(w, r, rules)
}

// CreateSpendingRule godoc
//
// @Id 				CreateSpendingRule
//
// @Summary 		Create a spending rule
// @Description 	Assigns a category to the payments whose counterparty (else the remittance information) contains the
// @Description 	pattern, past payments included. The longest matching pattern wins. A category of the income is only
// @Description 	assigned to money in, and one of the spending to money out and card refunds.
// @Tags 			Spending
// @Accept 			json
// @Produce 		json
// @Param 			rule body 		handlers.SpendingRuleInput true "rule (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.SpendingRule 	"Rule"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-pattern-invalid, spending-category-invalid, spending-limit-exceeded)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found (category)"
// @Failure 		409 {object} 	render.ErrorResponse 	"Conflict (spending-rule-exists)"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/rules [post]
func CreateSpendingRule(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	var input SpendingRuleInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingPatternInvalid)
		return
	}
	rule, err := clients.C().Transaction().CreateSpendingRule(r.Context(), &transactionpb.CreateSpendingRuleRequest{
		UserId: userID, Pattern: input.Pattern, CategoryId: input.CategoryID,
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingRuleFromProto(rule))
}

// UpdateSpendingRule godoc
//
// @Id 				UpdateSpendingRule
//
// @Summary 		Change the text or the category of a spending rule
// @Tags 			Spending
// @Accept 			json
// @Produce 		json
// @Param 			id path 		string true 				"rule ID"
// @Param 			rule body 		handlers.SpendingRuleInput true "rule (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.SpendingRule 	"Rule"
// @Failure 		400 {object} 	render.ErrorResponse 	"Bad Request (spending-pattern-invalid, spending-category-invalid)"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found (rule or category)"
// @Failure 		409 {object} 	render.ErrorResponse 	"Conflict (spending-rule-exists)"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/rules/{id} [put]
func UpdateSpendingRule(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := spendingRequest(w, r, true)
	if !ok {
		return
	}
	var input SpendingRuleInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		render.BadRequest(w, r, models.ErrSpendingPatternInvalid)
		return
	}
	rule, err := clients.C().Transaction().UpdateSpendingRule(r.Context(), &transactionpb.UpdateSpendingRuleRequest{
		UserId: userID, Id: id.String(), Pattern: input.Pattern, CategoryId: input.CategoryID,
	})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.JSON(w, r, mappers.SpendingRuleFromProto(rule))
}

// DeleteSpendingRule godoc
//
// @Id 				DeleteSpendingRule
//
// @Summary 		Delete a spending rule
// @Tags 			Spending
// @Param 			id path 		string true 			"rule ID"
// @Security 		Bearer
// @Success 		200 {string} 	string 					"Status OK"
// @Failure 		401 {string} 	string 					"Permission denied"
// @Failure 		404 {string} 	string 					"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 	"Internal Server Error"
// @Router /api/v1/spending/rules/{id} [delete]
func DeleteSpendingRule(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := spendingRequest(w, r, true)
	if !ok {
		return
	}
	if _, err := clients.C().Transaction().DeleteSpendingRule(r.Context(), &transactionpb.DeleteSpendingRuleRequest{
		UserId: userID, Id: id.String(),
	}); err != nil {
		spendingFailed(w, r, err)
		return
	}
	render.OK(w, r)
}
