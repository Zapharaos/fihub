package models

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	// GoalNameMaxLength is the maximum length of the name of a goal
	GoalNameMaxLength = 100
	// MaxGoals is the maximum number of goals of a user
	MaxGoals = 50
	// MaxGoalYears is the furthest target date
	MaxGoalYears = 60
	// MaxGoalAccounts is the maximum number of accounts chosen for a goal
	MaxGoalAccounts = 500
)

// Statuses of a goal
const (
	GoalReached = "reached"  // the value is at least the target
	GoalOnTrack = "on_track" // the monthly saving is enough in the central scenario
	GoalBehind  = "behind"
	GoalOverdue = "overdue" // the target date is past and the target is not reached
)

var (
	ErrGoalInvalid         = errors.New("goal-invalid")
	ErrGoalNameInvalid     = errors.New("goal-name-invalid")
	ErrGoalCurrencyInvalid = errors.New("goal-currency-invalid")
	ErrGoalAmountInvalid   = errors.New("goal-amount-invalid")
	ErrGoalDateInvalid     = errors.New("goal-date-invalid")
	ErrGoalRateInvalid     = errors.New("goal-rate-invalid")
	ErrGoalAccountsInvalid = errors.New("goal-accounts-invalid")
	ErrGoalLimit           = errors.New("goal-limit-exceeded")
	ErrGoalNotFound        = errors.New("goal-not-found")

	maxGoalRate = decimal.NewFromInt(30)
)

// GoalInput is what the user enters about a goal
type GoalInput struct {
	Name     string `json:"name" db:"name" example:"House deposit"`
	Currency string `json:"currency" db:"currency" example:"EUR"`
	// Target is the amount to reach, in the money of today
	Target     decimal.Decimal `json:"target" db:"target" swaggertype:"string" example:"100000"`
	TargetDate string          `json:"target_date" db:"target_date" example:"2035-01-01"`
	// Monthly is the monthly saving, in the money of today (null: the suggested one)
	Monthly *decimal.Decimal `json:"monthly" db:"monthly" swaggertype:"string" example:"500"`
	// ReturnRate is the expected yearly return of the central scenario before inflation, in %
	ReturnRate decimal.Decimal `json:"return_rate" db:"return_rate" swaggertype:"string" example:"4"`
	// Inflation is the yearly inflation, in %
	Inflation decimal.Decimal `json:"inflation" db:"inflation" swaggertype:"string" example:"2"`
	// AllAccounts counts every account, the ones to come included; else only AccountIDs
	AllAccounts bool        `json:"all_accounts" db:"all_accounts"`
	AccountIDs  []uuid.UUID `json:"account_ids" db:"-"`
}

// Goal is a goal of a user
type Goal struct {
	ID uuid.UUID `json:"id" db:"id"`
	GoalInput
}

// GoalPoint is the projected value on a day, in the money of today
type GoalPoint struct {
	Date       string `json:"date" example:"2026-01-31"`
	Cautious   string `json:"cautious" example:"50000"`
	Central    string `json:"central" example:"51000"`
	Optimistic string `json:"optimistic" example:"52000"`
}

// GoalDetail is a goal, its progress and its projection, in the currency of the goal. The figures are empty when the
// exchange rate is unknown.
type GoalDetail struct {
	Goal
	// Status is reached, on_track, behind or overdue
	Status string `json:"status" enums:"reached,on_track,behind,overdue"`
	Value  string `json:"value" example:"50000"`
	// Progress is the value in % of the target
	Progress string `json:"progress" example:"50"`
	// SuggestedMonthly is the average of the net flows of the last complete months, at most 12 (empty: not enough history)
	SuggestedMonthly string `json:"suggested_monthly" example:"450"`
	// RequiredMonthly is the monthly saving which reaches the target in the central scenario (empty: the date is past)
	RequiredMonthly string `json:"required_monthly" example:"520"`
	// Points by month, from the last snapshot to the target date (empty: the date is past)
	Points []GoalPoint `json:"points"`
}

// Goals are the goals of a user
type Goals struct {
	Goals []GoalDetail `json:"goals"`
}

// Normalize validates a goal. The currency and the owner of the accounts are checked by the portfolio service. A past
// date is accepted: an old goal can still be renamed or imported.
func (g *GoalInput) Normalize(now time.Time) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" || utf8.RuneCountInString(g.Name) > GoalNameMaxLength {
		return ErrGoalNameInvalid
	}
	g.Currency = strings.ToUpper(strings.TrimSpace(g.Currency))
	if !amountIn(g.Target, decimal.Zero, maxPropertyAmount) {
		return ErrGoalAmountInvalid
	}
	if g.Target = g.Target.Round(2); !g.Target.IsPositive() {
		return ErrGoalAmountInvalid
	}
	if g.Monthly != nil {
		if !amountIn(*g.Monthly, decimal.Zero, maxPropertyAmount) {
			return ErrGoalAmountInvalid
		}
		monthly := g.Monthly.Round(2)
		g.Monthly = &monthly
	}
	var ok bool
	if g.TargetDate, ok = normalizeDay(g.TargetDate, now.UTC().AddDate(MaxGoalYears, 0, 0).Format(time.DateOnly)); !ok {
		return ErrGoalDateInvalid
	}
	if !amountIn(g.ReturnRate, decimal.Zero, maxGoalRate) || !amountIn(g.Inflation, decimal.Zero, maxGoalRate) {
		return ErrGoalRateInvalid
	}
	g.ReturnRate, g.Inflation = g.ReturnRate.Round(2), g.Inflation.Round(2)
	if g.AllAccounts {
		g.AccountIDs = []uuid.UUID{}
		return nil
	}
	seen := map[uuid.UUID]bool{}
	ids := []uuid.UUID{}
	for _, id := range g.AccountIDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if g.AccountIDs = ids; len(ids) == 0 || len(ids) > MaxGoalAccounts || seen[uuid.Nil] {
		return ErrGoalAccountsInvalid
	}
	return nil
}
