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

// Kinds of goal
const (
	GoalKindValue  = "value"  // what the accounts are worth, the market included
	GoalKindSaving = "saving" // the deposits minus the withdrawals since the start date
)

// Statuses of a goal
const (
	GoalReached    = "reached"
	GoalOnTrack    = "on_track" // the average saving is enough to reach the target in time
	GoalBehind     = "behind"
	GoalOverdue    = "overdue"     // the target date is past and the target is not reached
	GoalInProgress = "in_progress" // no target date, or not enough history to tell
)

var (
	ErrGoalInvalid         = errors.New("goal-invalid")
	ErrGoalNameInvalid     = errors.New("goal-name-invalid")
	ErrGoalCurrencyInvalid = errors.New("goal-currency-invalid")
	ErrGoalAmountInvalid   = errors.New("goal-amount-invalid")
	ErrGoalDateInvalid     = errors.New("goal-date-invalid")
	ErrGoalShareInvalid    = errors.New("goal-share-invalid")
	ErrGoalAccountsInvalid = errors.New("goal-accounts-invalid")
	ErrGoalLimit           = errors.New("goal-limit-exceeded")
	ErrGoalNotFound        = errors.New("goal-not-found")

	maxGoalShare = decimal.NewFromInt(100)
)

// GoalInput is what the user enters about a goal
type GoalInput struct {
	Name string `json:"name" db:"name" example:"House deposit"`
	// Kind is value (what the accounts are worth) or saving (the deposits minus the withdrawals since the start date)
	Kind     string `json:"kind" db:"kind" enums:"value,saving"`
	Currency string `json:"currency" db:"currency" example:"EUR"`
	// Target is the amount to reach
	Target decimal.Decimal `json:"target" db:"target" swaggertype:"string" example:"100000"`
	// StartDate is the day from which the saving is followed
	StartDate string `json:"start_date" db:"start_date" example:"2026-01-01"`
	// TargetDate is optional
	TargetDate *string `json:"target_date" db:"target_date" example:"2035-01-01"`
	// Share is the part of the accounts kept for this goal, in %
	Share decimal.Decimal `json:"share" db:"share" swaggertype:"string" example:"100"`
	// AllAccounts counts every account, the ones to come included; else only AccountIDs
	AllAccounts bool        `json:"all_accounts" db:"all_accounts"`
	AccountIDs  []uuid.UUID `json:"account_ids" db:"-"`
}

// Goal is a goal of a user
type Goal struct {
	ID uuid.UUID `json:"id" db:"id"`
	GoalInput
}

// GoalPoint is the progress on a day: what it was, or what it becomes at the average saving
type GoalPoint struct {
	Date      string `json:"date" example:"2026-01-31"`
	Value     string `json:"value" example:"50000"`
	Projected bool   `json:"projected"`
}

// GoalMonth is what was saved in a month: the deposits minus the withdrawals
type GoalMonth struct {
	Month string `json:"month" example:"2026-01-01"`
	Saved string `json:"saved" example:"400"`
}

// GoalDetail is a goal and its progress, in the currency of the goal and for its share of the accounts. The figures are
// empty when the exchange rate is unknown.
type GoalDetail struct {
	Goal
	// Status is reached, on_track, behind, overdue or in_progress (no target date, or not enough history)
	Status string `json:"status" enums:"reached,on_track,behind,overdue,in_progress"`
	Value  string `json:"value" example:"50000"`
	// Progress is the value in % of the target
	Progress string `json:"progress" example:"50"`
	// Monthly is the average saving of the complete months since MonthlyFrom (empty: not enough history)
	Monthly string `json:"monthly" example:"450"`
	// MonthlyFrom is the first month of the average: the start of the goal, or up to 12 months ago while less than 3 are complete
	MonthlyFrom string `json:"monthly_from" example:"2026-01-01"`
	// RequiredMonthly is the monthly saving which reaches the target in time (empty: no date to come)
	RequiredMonthly string `json:"required_monthly" example:"520"`
	// EstimatedDate is when the average saving reaches the target (empty: reached, never or too far)
	EstimatedDate string `json:"estimated_date" example:"2034-02-01"`
	// Points by month: the history, then the projection until the estimated date
	Points []GoalPoint `json:"points"`
	Months []GoalMonth `json:"months"`
}

// Goals are the goals of a user
type Goals struct {
	Goals []GoalDetail `json:"goals"`
}

// Normalize validates a goal. The currency and the owner of the accounts are checked by the portfolio service. A past
// target date is accepted: an old goal can still be renamed or imported.
func (g *GoalInput) Normalize(now time.Time) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" || utf8.RuneCountInString(g.Name) > GoalNameMaxLength {
		return ErrGoalNameInvalid
	}
	if g.Kind != GoalKindValue && g.Kind != GoalKindSaving {
		return ErrGoalInvalid
	}
	g.Currency = strings.ToUpper(strings.TrimSpace(g.Currency))
	if !amountIn(g.Target, decimal.Zero, maxPropertyAmount) {
		return ErrGoalAmountInvalid
	}
	if g.Target = g.Target.Round(2); !g.Target.IsPositive() {
		return ErrGoalAmountInvalid
	}
	if !amountIn(g.Share, decimal.Zero, maxGoalShare) {
		return ErrGoalShareInvalid
	}
	if g.Share = g.Share.Round(2); !g.Share.IsPositive() {
		return ErrGoalShareInvalid
	}
	var ok bool
	// a day ahead: it can already be tomorrow where the user is
	if g.StartDate, ok = normalizeDay(g.StartDate, now.UTC().AddDate(0, 0, 1).Format(time.DateOnly)); !ok {
		return ErrGoalDateInvalid
	}
	if g.TargetDate, ok = normalizeOptionalDay(g.TargetDate, g.StartDate); !ok ||
		g.TargetDate != nil && *g.TargetDate > now.UTC().AddDate(MaxGoalYears, 0, 0).Format(time.DateOnly) {
		return ErrGoalDateInvalid
	}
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
