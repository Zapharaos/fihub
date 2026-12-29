package handlers

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// ProfileSpendingCategory is a spending category of a profile bundle, with its budget and its rules
type ProfileSpendingCategory struct {
	models.SpendingCategory
	// Currency is the one of the budget
	Currency string `json:"currency,omitempty" example:"EUR"`
	// Rules are the texts of the counterparties going to this category
	Rules []string `json:"rules,omitempty"`
}

// ProfileTransaction is a transaction of a profile bundle
type ProfileTransaction struct {
	models.TransactionInput
	// SpendingCategoryID is the category of the bundle chosen by hand (absent: automatic)
	SpendingCategoryID *uuid.UUID `json:"spending_category_id,omitempty"`
}

// exportSpending returns the spending categories of a user, and the ones chosen by hand by transaction
func exportSpending(ctx context.Context, userID, currency string) ([]ProfileSpendingCategory, map[string]string, error) {
	list, err := clients.C().Transaction().ListSpendingCategories(ctx, &transactionpb.ListSpendingCategoriesRequest{UserId: userID})
	if err != nil {
		return nil, nil, err
	}
	rules, err := clients.C().Transaction().ListSpendingRules(ctx, &transactionpb.ListSpendingRulesRequest{UserId: userID})
	if err != nil {
		return nil, nil, err
	}
	chosen, err := clients.C().Transaction().ListPaymentCategories(ctx, &transactionpb.ListPaymentCategoriesRequest{UserId: userID})
	if err != nil {
		return nil, nil, err
	}
	patterns := map[string][]string{}
	for _, rule := range rules.GetRules() {
		patterns[rule.GetCategoryId()] = append(patterns[rule.GetCategoryId()], rule.GetPattern())
	}
	var categories []ProfileSpendingCategory
	for _, c := range list.GetCategories() {
		category := ProfileSpendingCategory{SpendingCategory: mappers.SpendingCategoryFromProto(c), Rules: patterns[c.GetId()]}
		if len(category.Budgets) > 0 {
			category.Currency = currency
		}
		categories = append(categories, category)
	}
	return categories, chosen.GetCategories(), nil
}

// importSpending adds the spending categories of a bundle, their budgets and their rules. What the user already set is
// kept: only what is missing is filled. It returns the category of this instance for each one of the bundle.
func importSpending(ctx context.Context, userID, currency string, bundle []ProfileSpendingCategory, result *ProfileImportResult) (map[uuid.UUID]uuid.UUID, error) {
	client := clients.C().Transaction()
	list, err := client.ListSpendingCategories(ctx, &transactionpb.ListSpendingCategoriesRequest{UserId: userID})
	if err != nil {
		return nil, err
	}
	rules, err := client.ListSpendingRules(ctx, &transactionpb.ListSpendingRulesRequest{UserId: userID})
	if err != nil {
		return nil, err
	}
	normalize := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	byKey, byName, ruled := map[string]*transactionpb.SpendingCategory{}, map[string]*transactionpb.SpendingCategory{}, map[string]bool{}
	index := func(c *transactionpb.SpendingCategory) {
		if c.GetKey() != "" {
			byKey[c.GetKey()] = c
		}
		if c.GetName() != "" {
			byName[normalize(c.GetName())] = c
		}
	}
	for _, c := range list.GetCategories() {
		index(c)
	}
	for _, rule := range rules.GetRules() {
		ruled[normalize(rule.GetPattern())] = true
	}

	ids := map[uuid.UUID]uuid.UUID{}
	for _, c := range bundle {
		name := c.Name
		if name == "" && c.Key != "" {
			name = strings.ToUpper(c.Key[:1]) + c.Key[1:] // the user deleted this default category
		}
		failed := func(what string, err error) {
			result.Errors = append(result.Errors, "spending category "+name+what+": "+err.Error())
		}
		target := byKey[c.Key]
		if target == nil {
			target = byName[normalize(name)]
		}
		if target != nil && target.GetIncome() != c.Income {
			target = nil // the creation is refused: the name is taken by the other kind
		}
		if target == nil {
			if target, err = client.CreateSpendingCategory(ctx, &transactionpb.CreateSpendingCategoryRequest{UserId: userID, Name: name, Icon: c.Icon, Income: c.Income}); err != nil {
				failed("", err)
				continue
			}
			index(target)
			result.SpendingCreated++
		} else {
			result.SpendingExisting++
			request := &transactionpb.UpdateSpendingCategoryRequest{UserId: userID, Id: target.GetId(), Name: target.GetName(), Icon: target.GetIcon()}
			if request.Name == "" {
				request.Name = c.Name
			}
			if request.Icon == "" {
				request.Icon = c.Icon
			}
			if request.Name != target.GetName() || request.Icon != target.GetIcon() {
				if updated, err := client.UpdateSpendingCategory(ctx, request); err != nil {
					failed("", err)
				} else {
					target = updated
					index(target)
				}
			}
		}
		ids[c.ID] = mappers.SpendingCategoryFromProto(target).ID

		if len(c.Budgets) > 0 && len(target.GetBudgets()) == 0 {
			if c.Currency != currency {
				result.Errors = append(result.Errors, "spending category "+name+": budget in "+c.Currency+" skipped, your analysis currency is "+currency)
			} else {
				if _, err := client.SetSpendingBudgets(ctx, &transactionpb.SetSpendingBudgetsRequest{UserId: userID, Id: target.GetId(), Budgets: mappers.SpendingBudgetsToProto(c.Budgets)}); err != nil {
					failed(" (budgets)", err)
				}
			}
		}
		for _, pattern := range c.Rules {
			if ruled[normalize(pattern)] {
				continue
			}
			if _, err := client.CreateSpendingRule(ctx, &transactionpb.CreateSpendingRuleRequest{UserId: userID, Pattern: pattern, CategoryId: target.GetId()}); err != nil {
				failed(" (rule "+pattern+")", err)
				continue
			}
			ruled[normalize(pattern)] = true
		}
	}
	return ids, nil
}

// importRecurring adds what a bundle says about the recurring payees. What the user already said is kept.
func importRecurring(ctx context.Context, userID, currency string, choices map[string]string, result *ProfileImportResult) error {
	analysis, err := clients.C().Transaction().GetSpendingAnalysis(ctx, &transactionpb.GetSpendingAnalysisRequest{UserId: userID, Currency: currency})
	if err != nil {
		return err
	}
	for payee, choice := range choices {
		if _, said := analysis.GetChoices()[payee]; said {
			continue
		}
		if _, err := clients.C().Transaction().SetRecurringPayee(ctx, &transactionpb.SetRecurringPayeeRequest{UserId: userID, Payee: payee, Choice: choice}); err != nil {
			result.Errors = append(result.Errors, "recurring payment "+payee+": "+err.Error())
		}
	}
	return nil
}

// spendingTooLarge tells whether a bundle holds more than what a user can create
func spendingTooLarge(categories []ProfileSpendingCategory) bool {
	rules, budgets := 0, 0
	for _, c := range categories {
		rules += len(c.Rules)
		budgets += len(c.Budgets)
	}
	return len(categories) > models.SpendingMaxCategories || rules > models.SpendingMaxRules ||
		budgets > models.SpendingMaxCategories*models.SpendingMaxMonths
}

// exportSpendingChecks returns the months checked by a user, without those which changed since
func exportSpendingChecks(ctx context.Context, userID string) ([]string, error) {
	var months []string
	// at most 40 years
	const years = models.SpendingMaxMonths / 12
	for last, end := time.Now().UTC().Year(), time.Now().UTC().Year()-40; last > end; last -= years {
		spending, err := clients.C().Transaction().GetSpending(ctx, &transactionpb.GetSpendingRequest{UserId: userID,
			Month: strconv.Itoa(last) + "-12", Months: models.SpendingMaxMonths})
		if err != nil {
			return nil, err
		}
		for _, check := range spending.GetChecks() {
			if !check.GetChanged() {
				months = append(months, check.GetMonth())
			}
		}
		if int(spending.GetFirstYear()) > last-years || spending.GetFirstYear() == 0 {
			break
		}
	}
	return months, nil
}
