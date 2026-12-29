package service

import (
	"context"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/transaction/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

// budgetThresholds are the shares of a budget (percent) raising an alert, the highest first
var budgetThresholds = []int64{100, 80}

// BudgetAlertData is the data of a budget notification
type BudgetAlertData struct {
	CategoryID string `json:"category_id"`
	// Category is a readable name for the external channels
	Category string `json:"category"`
	// CategoryKey is set for a default category which was not renamed: the client translates it
	CategoryKey string `json:"category_key,omitempty"`
	Month       string `json:"month"` // YYYY-MM
	Spent       string `json:"spent"`
	Budget      string `json:"budget"`
	Currency    string `json:"currency"`
	Percent     int64  `json:"percent"` // rounded down: 100 means that the budget is reached
}

// CheckAllBudgets checks the budgets of every user (scheduler: it covers the payments entered by hand or imported)
func (m *BankManager) CheckAllBudgets(ctx context.Context) error {
	return m.checkBudgets(ctx, uuid.NullUUID{})
}

// checkBudgets notifies the budgets of the current month which reach a threshold, for a user (invalid: all of them).
// shortcut: the payments booked after the end of their month raise no alert, check the previous month too if it matters.
func (m *BankManager) checkBudgets(ctx context.Context, only uuid.NullUUID) error {
	repo := repositories.Spending()
	if repo == nil || m.Notify == nil {
		return nil
	}
	users, err := repo.BudgetUsers(only)
	if err != nil {
		return err
	}
	month := monthStart(m.now())
	for _, user := range users {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := m.checkUserBudgets(ctx, user, month); err != nil {
			zap.L().Warn("Check budgets", zap.String("user_id", user.ID.String()), zap.Error(err))
		}
	}
	return nil
}

func (m *BankManager) checkUserBudgets(ctx context.Context, user models.BudgetUser, month time.Time) error {
	repo := repositories.Spending()
	categories, err := repo.ListCategories(user.ID)
	if err != nil {
		return err
	}
	spending, _, err := loadSpending(ctx, user.ID, month, 1, user.Currency)
	if err != nil {
		return err
	}
	spent := map[uuid.UUID]string{}
	for _, c := range spending.Categories {
		if c.CategoryID != nil {
			spent[*c.CategoryID] = c.Amounts[0]
		}
	}
	for _, category := range categories {
		budget, err := decimal.NewFromString(category.Budget)
		if err != nil || !budget.IsPositive() || spent[category.ID] == "" {
			continue
		}
		amount, err := decimal.NewFromString(spent[category.ID])
		if err != nil {
			return err
		}
		percent := amount.Mul(decimal.NewFromInt(100)).Div(budget).Floor().IntPart()
		notify := false
		// the lower thresholds are marked too: a refund must not raise them afterwards
		for _, threshold := range budgetThresholds {
			if percent < threshold {
				continue
			}
			first, err := repo.MarkBudgetAlert(user.ID, category.ID, category.Budget, threshold, month)
			if err != nil {
				return err
			}
			// only the highest one reached counts: 80 % is no news once 100 % was notified
			notify = notify || first && (threshold == 100 || percent < 100)
		}
		if notify {
			data := BudgetAlertData{CategoryID: category.ID.String(), Category: category.Name, Month: month.Format(monthLayout),
				Spent: money(amount), Budget: category.Budget, Currency: spending.Currency, Percent: percent}
			if category.Name == "" {
				data.CategoryKey = category.Key
				data.Category = strings.ToUpper(category.Key[:1]) + category.Key[1:]
			}
			m.Notify(user.ID, models.NotificationAlertBudget, data)
		}
	}
	return nil
}
