package models

import (
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	// SpendingCategoryNameMaxLength is the maximum length of the name of a category
	SpendingCategoryNameMaxLength = 60
	// SpendingIconMaxLength is the maximum length of an icon: an emoji can be made of several characters
	SpendingIconMaxLength = 10
	// SpendingImageMaxBytes is the maximum size of an image used as icon (96x96 pixels, even uncompressed)
	SpendingImageMaxBytes = 40 << 10
	// SpendingPatternMaxLength is the maximum length of the pattern of a rule
	SpendingPatternMaxLength = 100
	// SpendingMaxCategories and SpendingMaxRules bound what a user can create
	SpendingMaxCategories = 100
	SpendingMaxRules      = 500
	// SpendingMaxRecurring bounds the payees said to be recurring, or not
	SpendingMaxRecurring = 1000
	// SpendingMaxBudget is the highest monthly budget
	SpendingMaxBudget = 1_000_000_000
	// SpendingMaxMonths is the longest period of the spending view
	SpendingMaxMonths = 240
	// SpendingInvestmentsKey is the default category left out of the spending
	SpendingInvestmentsKey = "investments"
	// SpendingUncategorized filters the payments without category
	SpendingUncategorized = "none"
	// SpendingFeesKey is the default category of the bank fees
	SpendingFeesKey = "fees"
	// IncomeInterestKey is the default category of the interest and dividends
	IncomeInterestKey = "interest"
)

var (
	ErrUserIDInvalid            = errors.New("user-id-invalid")
	ErrSpendingNameInvalid      = errors.New("spending-name-invalid")
	ErrSpendingIconInvalid      = errors.New("spending-icon-invalid")
	ErrSpendingBudgetInvalid    = errors.New("spending-budget-invalid")
	ErrSpendingPatternInvalid   = errors.New("spending-pattern-invalid")
	ErrSpendingCategoryInvalid  = errors.New("spending-category-invalid")
	ErrSpendingCategoryExists   = errors.New("spending-category-exists")
	ErrSpendingRuleExists       = errors.New("spending-rule-exists")
	ErrSpendingLimitExceeded    = errors.New("spending-limit-exceeded")
	ErrSpendingPayeeInvalid     = errors.New("spending-payee-invalid")
	ErrSpendingPeriodInvalid    = errors.New("spending-period-invalid")
	ErrSpendingCategoryNotFound = errors.New("spending-category-not-found")
	ErrSpendingRuleNotFound     = errors.New("spending-rule-not-found")
)

// SpendingCategory is a spending category of a user
type SpendingCategory struct {
	ID uuid.UUID `json:"id" db:"id"`
	// Key identifies a default category (empty for a category created by the user)
	Key string `json:"key" db:"key" example:"groceries"`
	// Name is the name given by the user (empty: translate the key)
	Name string `json:"name" db:"name"`
	// Icon is the emoji or the small image (data URL) chosen by the user (empty: the default one)
	Icon string `json:"icon" db:"icon" example:"🐾"`
	// Income tells a category of the money in from one of the spending. It never changes.
	Income bool `json:"income" db:"income"`
	// Budget is the monthly budget of the current month, in the analysis currency of the user (empty: none)
	Budget string `json:"budget" db:"budget" example:"250"`
	// Budgets is the history of the budget, oldest first (only in the list of categories)
	Budgets []SpendingBudget `json:"budgets,omitempty" db:"-"`
}

// SpendingBudget is the monthly budget of a category from a month until the next one
type SpendingBudget struct {
	Month string `json:"month" db:"month" example:"2026-12"`
	// Amount is empty when there is no budget from this month
	Amount string `json:"amount" db:"amount" example:"250"`
}

// BudgetUser is a user with budgets and their alert turned on
type BudgetUser struct {
	ID       uuid.UUID `db:"id"`
	Currency string    `db:"analysis_currency"`
}

// SpendingRule assigns a category to the payments whose counterparty contains the pattern
type SpendingRule struct {
	ID         uuid.UUID `json:"id" db:"id"`
	Pattern    string    `json:"pattern" db:"pattern" example:"supermarket"`
	CategoryID uuid.UUID `json:"category_id" db:"category_id"`
}

// SpendingCategoryTotal is the spending of a category, one amount per month of the view
type SpendingCategoryTotal struct {
	// CategoryID is null for the payments without category
	CategoryID *uuid.UUID `json:"category_id"`
	Amounts    []string   `json:"amounts"`
}

// Spending is the monthly spending per category of the bank accounts of a user
type Spending struct {
	Currency string `json:"currency" example:"EUR"`
	// Months lists the months of the view (YYYY-MM), oldest first
	Months     []string                `json:"months"`
	Categories []SpendingCategoryTotal `json:"categories"`
	Totals     []string                `json:"totals"`
	// Income is the total of the income categories, per month
	Income []string `json:"income"`
	// IncomeCategories is the money in (positive) by category; without category for the other income
	IncomeCategories []SpendingCategoryTotal `json:"income_categories"`
	// Invested is what went to the investments, less what came back, per month
	Invested []string `json:"invested"`
	// Checks lists the months of the view checked by the user
	Checks []SpendingCheck `json:"checks"`
	// AccountCount is the number of bank accounts of the user (0: no bank account linked)
	AccountCount     int64 `json:"account_count"`
	Converted        bool  `json:"converted"`
	MissingRateCount int64 `json:"missing_rate_count"`
	// FirstYear is the year of the first bank transaction (0: none)
	FirstYear int32 `json:"first_year" example:"2024"`
}

// SpendingCheck is a month checked by the user
type SpendingCheck struct {
	Month     string    `json:"month" db:"month" example:"2026-12"`
	CheckedAt time.Time `json:"checked_at" db:"checked_at"`
	// Changed tells that a payment of the month was added, removed, modified or moved to another category since
	Changed bool `json:"changed" db:"-"`
	// Fingerprint sums up the month when it was checked
	Fingerprint string `json:"-" db:"fingerprint"`
}

// SpendingPayment is a bank transaction with its category
type SpendingPayment struct {
	ID           uuid.UUID `json:"id"`
	Date         time.Time `json:"date"`
	AccountID    uuid.UUID `json:"account_id"`
	AccountName  string    `json:"account_name"`
	Counterparty string    `json:"counterparty"`
	Description  string    `json:"description"`
	// Amount is positive for money out, negative for money in
	Amount   string `json:"amount" example:"19.5"`
	Currency string `json:"currency" example:"EUR"`
	// Converted is the amount in the analysis currency of the user (empty: no exchange rate)
	Converted string `json:"converted" example:"19.5"`
	// CategoryID is null when no category was found
	CategoryID *uuid.UUID `json:"category_id"`
	// Manual tells that the category was chosen by the user
	Manual bool `json:"manual"`
	// Counted tells whether the payment is part of the spending (false: income, investment)
	Counted bool `json:"counted"`
}

// States of a recurring payment
const (
	RecurringActive  = "active"
	RecurringNew     = "new"
	RecurringLate    = "late"
	RecurringStopped = "stopped"
)

// What the user can say about a payee, besides one of the RecurringPeriods
const (
	RecurringNone = "none" // not a recurring payment
	RecurringAuto = "auto" // recurring, with the closest period
)

// RecurringPeriods are the possible times between two recurring payments: weeks (w) or months (m)
var RecurringPeriods = []string{"1w", "2w", "1m", "2m", "3m", "6m", "12m"}

// IsRecurringChoice checks what a user says about a payee
func IsRecurringChoice(choice string) bool {
	return choice == RecurringNone || choice == RecurringAuto || slices.Contains(RecurringPeriods, choice)
}

// SpendingAnalysis is what the bank payments tell about the habits of a user and the end of the current month
type SpendingAnalysis struct {
	Currency string `json:"currency" example:"EUR"`
	// Recurring lists the recurring payments, the next one to come first
	Recurring []RecurringPayment `json:"recurring"`
	// Payees lists the other ones, those paid most often first
	Payees []SpendingPayee `json:"payees"`
	// Choices is what the user said about some payees: "none" (not recurring), "auto" (recurring) or a period
	Choices map[string]string `json:"choices"`
	// Forecast is null without any earlier month to compare with
	Forecast *SpendingForecast `json:"forecast"`
}

// SpendingPayee is a payee of the bank payments
type SpendingPayee struct {
	// Payee groups its payments
	Payee string `json:"payee" example:"city gym"`
	Name  string `json:"name" example:"City Gym"`
}

// RecurringPayment is a payment coming back at a regular pace
type RecurringPayment struct {
	Payee string `json:"payee" example:"city gym"`
	Name  string `json:"name" example:"City Gym"`
	// CategoryID is null when no category was found
	CategoryID *uuid.UUID `json:"category_id"`
	// Period is the time between two payments, in weeks or months
	Period string `json:"period" enums:"1w,2w,1m,2m,3m,6m,12m"`
	// Amount is the last one paid
	Amount string `json:"amount" example:"29.9"`
	// PreviousAmount is the one before a recent change of price (empty: none)
	PreviousAmount string `json:"previous_amount" example:"24.9"`
	FirstDate      string `json:"first_date" example:"2026-01-05"`
	LastDate       string `json:"last_date" example:"2026-12-05"`
	NextDate       string `json:"next_date" example:"2027-01-05"`
	State          string `json:"state" enums:"active,new,late,stopped"`
	// Manual tells that the user picked this payee, or its period
	Manual bool `json:"manual"`
	// TransactionID is the last payment
	TransactionID uuid.UUID `json:"transaction_id"`
}

// SpendingForecast estimates the spending of the current month: Total = Spent + Recurring + Usual
type SpendingForecast struct {
	Month string `json:"month" example:"2026-12"`
	Spent string `json:"spent"`
	// Recurring is the amount of the recurring payments still to come this month
	Recurring string `json:"recurring"`
	// Usual is the usual spending for the days left, without the recurring payments
	Usual string `json:"usual"`
	Total string `json:"total"`
	// Average is the spending of a usual month
	Average string `json:"average"`
	// Months is the number of past months used (1 to 6)
	Months   int32 `json:"months" example:"6"`
	DaysLeft int32 `json:"days_left" example:"12"`
	// Budgets has one line per category with a budget
	Budgets []SpendingBudgetForecast `json:"budgets"`
}

// SpendingBudgetForecast is the budget of a category at the end of the current month
type SpendingBudgetForecast struct {
	CategoryID uuid.UUID `json:"category_id"`
	Budget     string    `json:"budget"`
	Spent      string    `json:"spent"`
	Total      string    `json:"total"`
	// OverOn is the day when the budget should be exceeded (empty: it should not, or it already is)
	OverOn string `json:"over_on" example:"2026-12-24"`
}

// normalizeSpendingLabel trims a label and collapses its spaces; ok is false when it is empty or too long
func normalizeSpendingLabel(value string, maxLength int) (string, bool) {
	value = strings.Join(strings.Fields(value), " ")
	return value, value != "" && len([]rune(value)) <= maxLength
}

// NormalizeSpendingName validates the name of a category
func NormalizeSpendingName(name string) (string, error) {
	name, ok := normalizeSpendingLabel(name, SpendingCategoryNameMaxLength)
	if !ok {
		return "", ErrSpendingNameInvalid
	}
	return name, nil
}

// isSpendingImage checks a data URL holding a small PNG, JPEG or WebP image
func isSpendingImage(value string) bool {
	header, encoded, _ := strings.Cut(strings.TrimPrefix(value, "data:"), ";base64,")
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, header) ||
		len(encoded) > base64.StdEncoding.EncodedLen(SpendingImageMaxBytes) || strings.ContainsAny(encoded, "\r\n") {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	return err == nil && http.DetectContentType(data) == header
}

// NormalizeSpendingIcon validates the icon of a category: an emoji, a small image, or empty for the default icon
func NormalizeSpendingIcon(icon string) (string, error) {
	icon = strings.TrimSpace(icon)
	if strings.HasPrefix(icon, "data:") && isSpendingImage(icon) {
		return icon, nil
	}
	isText := func(r rune) bool {
		return r <= unicode.MaxASCII || r == unicode.ReplacementChar || unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsControl(r)
	}
	if len([]rune(icon)) > SpendingIconMaxLength || strings.ContainsFunc(icon, isText) {
		return "", ErrSpendingIconInvalid
	}
	return icon, nil
}

// ParseSpendingBudget parses a monthly budget, rounded to 2 decimals (empty: none, invalid result)
func ParseSpendingBudget(value string) (decimal.NullDecimal, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return decimal.NullDecimal{}, nil
	}
	amount, err := decimal.NewFromString(value)
	// no exponent: "1e999999999" would be expanded
	if err != nil || len(value) > 20 || strings.ContainsAny(value, "eE") {
		return decimal.NullDecimal{}, ErrSpendingBudgetInvalid
	}
	amount = amount.Round(2)
	if !amount.IsPositive() || amount.GreaterThan(decimal.NewFromInt(SpendingMaxBudget)) {
		return decimal.NullDecimal{}, ErrSpendingBudgetInvalid
	}
	return decimal.NewNullDecimal(amount), nil
}

// NormalizeSpendingPattern validates the pattern of a rule
func NormalizeSpendingPattern(pattern string) (string, error) {
	pattern, ok := normalizeSpendingLabel(pattern, SpendingPatternMaxLength)
	if !ok {
		return "", ErrSpendingPatternInvalid
	}
	return pattern, nil
}
