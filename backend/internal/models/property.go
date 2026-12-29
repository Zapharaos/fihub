package models

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	// PropertyNameMaxLength is the maximum length of the name of a property or of a loan
	PropertyNameMaxLength = 100
	// MaxProperties is the maximum number of properties, and of loans, of a user
	MaxProperties = 100
	// MaxPropertyValuations is the maximum number of valuations of a property
	MaxPropertyValuations = 500
	// MaxLoanChanges is the maximum number of changes of a loan
	MaxLoanChanges = 100
	// MaxLoanMonths is the maximum duration of a loan
	MaxLoanMonths = 600

	// minPropertyDay bounds the days: the net worth is computed for each of them
	minPropertyDay = "1950-01-01"
)

var (
	ErrPropertyInvalid          = errors.New("property-invalid")
	ErrPropertyNameInvalid      = errors.New("property-name-invalid")
	ErrPropertyCurrencyInvalid  = errors.New("property-currency-invalid")
	ErrPropertyAmountInvalid    = errors.New("property-amount-invalid")
	ErrPropertyShareInvalid     = errors.New("property-share-invalid")
	ErrPropertyDateInvalid      = errors.New("property-date-invalid")
	ErrPropertyValuationInvalid = errors.New("property-valuation-invalid")
	ErrPropertyLimit            = errors.New("property-limit-exceeded")
	ErrPropertyNotFound         = errors.New("property-not-found")
	ErrLoanInvalid              = errors.New("loan-invalid")
	ErrLoanRateInvalid          = errors.New("loan-rate-invalid")
	ErrLoanMonthsInvalid        = errors.New("loan-months-invalid")
	ErrLoanPaymentInvalid       = errors.New("loan-payment-invalid")
	ErrLoanChangeInvalid        = errors.New("loan-change-invalid")
	ErrLoanNotFound             = errors.New("loan-not-found")

	maxPropertyAmount = decimal.New(1, 12)
	hundred           = decimal.NewFromInt(100)
)

// PropertyValuation is a value estimated by the user, until the next one
type PropertyValuation struct {
	Date  string          `json:"date" db:"valued_on" example:"2026-01-31"`
	Value decimal.Decimal `json:"value" db:"value" swaggertype:"string" example:"260000"`
}

// PropertyInput is what the user enters about a property. The amounts are the ones of the whole property.
type PropertyInput struct {
	Name          string          `json:"name" db:"name" example:"Apartment"`
	Currency      string          `json:"currency" db:"currency" example:"EUR"`
	PurchasedOn   string          `json:"purchased_on" db:"purchased_on" example:"2020-06-15"`
	PurchasePrice decimal.Decimal `json:"purchase_price" db:"purchase_price" swaggertype:"string" example:"240000"`
	// Fees of the purchase (notary, agency): not part of the value
	Fees decimal.Decimal `json:"fees" db:"fees" swaggertype:"string" example:"18000"`
	// Share owned by the user, in %
	Share decimal.Decimal `json:"share" db:"share" swaggertype:"string" example:"50"`
	// SoldOn is the day of the sale: the property is worth nothing from that day
	SoldOn *string `json:"sold_on" db:"sold_on" example:"2030-06-15"`
	// Valuations by day. The purchase price is the value until the first one.
	Valuations []PropertyValuation `json:"valuations" db:"-"`
}

// Property is a property of a user
type Property struct {
	ID uuid.UUID `json:"id" db:"id"`
	PropertyInput
}

// LoanChange is what changes on a loan from a day: a partial early repayment, a new rate, or both. Then the payment is
// the one entered, else the same one (KeepPayment), else computed so that the loan still ends on the same day.
type LoanChange struct {
	Date string `json:"date" db:"changed_on" example:"2026-01-31"`
	// Repaid is the capital repaid early, besides the monthly payment
	Repaid decimal.Decimal `json:"repaid" db:"repaid" swaggertype:"string" example:"10000"`
	// Rate is the new yearly rate without the insurance, in % (null: the same)
	Rate *decimal.Decimal `json:"rate" db:"rate" swaggertype:"string" example:"1.1"`
	// Payment is the new monthly payment without the insurance (null: see KeepPayment)
	Payment *decimal.Decimal `json:"payment" db:"payment" swaggertype:"string" example:"850"`
	// KeepPayment keeps the monthly payment: the loan ends sooner (or later if the rate rises)
	KeepPayment bool `json:"keep_payment" db:"keep_payment"`
}

// LoanInput is what the user enters about a loan. The amounts are the ones of the whole loan.
type LoanInput struct {
	// PropertyID is the property paid with the loan
	PropertyID *uuid.UUID      `json:"property_id" db:"property_id"`
	Name       string          `json:"name" db:"name" example:"Mortgage"`
	Currency   string          `json:"currency" db:"currency" example:"EUR"`
	Amount     decimal.Decimal `json:"amount" db:"amount" swaggertype:"string" example:"200000"`
	// Rate is the yearly rate without the insurance, in %
	Rate      decimal.Decimal `json:"rate" db:"rate" swaggertype:"string" example:"1.45"`
	StartedOn string          `json:"started_on" db:"started_on" example:"2020-06-15"`
	// Months is the duration: the first payment is one month after StartedOn
	Months int `json:"months" db:"months" example:"240"`
	// Payment is the monthly payment without the insurance (null: computed from the rate and the duration)
	Payment *decimal.Decimal `json:"payment" db:"payment" swaggertype:"string" example:"960.12"`
	// Insurance is the monthly insurance: shown, not part of the debt
	Insurance decimal.Decimal `json:"insurance" db:"insurance" swaggertype:"string" example:"25"`
	// Share owed by the user, in %
	Share decimal.Decimal `json:"share" db:"share" swaggertype:"string" example:"50"`
	// ClosedOn is the day of an early repayment in full: nothing is owed from that day
	ClosedOn *string `json:"closed_on" db:"closed_on" example:"2030-06-15"`
	// Changes by day
	Changes []LoanChange `json:"changes" db:"-"`
}

// Loan is a loan of a user
type Loan struct {
	ID uuid.UUID `json:"id" db:"id"`
	LoanInput
}

// PropertyDetail is a property and its figures of the day: the share of the user, in the base currency (empty
// when its exchange rate is unknown)
type PropertyDetail struct {
	Property
	Value string `json:"value" example:"130000"`
	// Debt is what is left to repay on the loans of the property
	Debt   string `json:"debt" example:"80000"`
	Equity string `json:"equity" example:"50000"`
}

// LoanDetail is a loan and its figures of the day
type LoanDetail struct {
	Loan
	// Remaining is what the user still owes, in the base currency (empty when its exchange rate is unknown)
	Remaining string `json:"remaining" example:"80000"`
	// MonthlyPayment is the current payment of the whole loan without the insurance, in its currency
	MonthlyPayment string `json:"monthly_payment" example:"960.12"`
	// EndsOn is the day of the last payment
	EndsOn string `json:"ends_on" example:"2040-06-15"`
}

// Properties are the properties and loans of a user
type Properties struct {
	BaseCurrency string           `json:"base_currency" example:"EUR"`
	Properties   []PropertyDetail `json:"properties"`
	Loans        []LoanDetail     `json:"loans"`
}

// NetWorthPoint is the net worth of a day: Financial + Property − Debt
type NetWorthPoint struct {
	Date string `json:"date" example:"2026-01-31"`
	// Financial is the value of the accounts (positions and cash)
	Financial string `json:"financial" example:"50000"`
	Property  string `json:"property" example:"130000"`
	Debt      string `json:"debt" example:"80000"`
	NetWorth  string `json:"net_worth" example:"100000"`
}

// NetWorth is the net worth over time, in the base currency
type NetWorth struct {
	BaseCurrency string `json:"base_currency" example:"EUR"`
	// HasProperty tells whether the user has any property or loan
	HasProperty bool            `json:"has_property"`
	Points      []NetWorthPoint `json:"points"`
}

// amountIn checks that an amount is between two others
func amountIn(d, low, high decimal.Decimal) bool {
	return AmountInBounds(d) && !d.LessThan(low) && !d.GreaterThan(high)
}

// normalizeDay checks a day; last is the last one accepted (empty: no limit)
func normalizeDay(value, last string) (string, bool) {
	day, err := ParseDay(value)
	if err != nil {
		return "", false
	}
	value = day.Format(time.DateOnly)
	return value, value >= minPropertyDay && (last == "" || value <= last)
}

// normalizeOptionalDay checks an optional day, not before first
func normalizeOptionalDay(value *string, first string) (*string, bool) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, true
	}
	day, ok := normalizeDay(*value, "")
	return &day, ok && day >= first
}

// normalizeOwned normalizes what a property and a loan have in common
func normalizeOwned(name, currency *string, share *decimal.Decimal) error {
	*name = strings.TrimSpace(*name)
	if *name == "" || utf8.RuneCountInString(*name) > PropertyNameMaxLength {
		return ErrPropertyNameInvalid
	}
	*currency = strings.ToUpper(strings.TrimSpace(*currency))
	if !amountIn(*share, decimal.Zero, hundred) {
		return ErrPropertyShareInvalid
	}
	if *share = share.Round(2); !share.IsPositive() {
		return ErrPropertyShareInvalid
	}
	return nil
}

// Normalize validates a property and sorts its valuations. The currency is checked by the portfolio service.
func (p *PropertyInput) Normalize(now time.Time) error {
	if err := normalizeOwned(&p.Name, &p.Currency, &p.Share); err != nil {
		return err
	}
	if !amountIn(p.PurchasePrice, decimal.Zero, maxPropertyAmount) || !amountIn(p.Fees, decimal.Zero, maxPropertyAmount) {
		return ErrPropertyAmountInvalid
	}
	p.PurchasePrice, p.Fees = p.PurchasePrice.Round(2), p.Fees.Round(2)
	today := now.UTC().Format(time.DateOnly)
	var ok bool
	if p.PurchasedOn, ok = normalizeDay(p.PurchasedOn, today); !ok {
		return ErrPropertyDateInvalid
	}
	if p.SoldOn, ok = normalizeOptionalDay(p.SoldOn, p.PurchasedOn); !ok {
		return ErrPropertyDateInvalid
	}
	if len(p.Valuations) > MaxPropertyValuations {
		return ErrPropertyValuationInvalid
	}
	p.Valuations = slices.Clone(p.Valuations)
	for i := range p.Valuations {
		v := &p.Valuations[i]
		if v.Date, ok = normalizeDay(v.Date, today); !ok || v.Date < p.PurchasedOn || !amountIn(v.Value, decimal.Zero, maxPropertyAmount) {
			return ErrPropertyValuationInvalid
		}
		v.Value = v.Value.Round(2)
	}
	slices.SortFunc(p.Valuations, func(a, b PropertyValuation) int { return strings.Compare(a.Date, b.Date) })
	for i := 1; i < len(p.Valuations); i++ {
		if p.Valuations[i].Date == p.Valuations[i-1].Date {
			return ErrPropertyValuationInvalid
		}
	}
	return nil
}

// Normalize validates a loan and sorts its changes. A payment equal to the interest is accepted: the capital is then
// repaid at the end. Whether the changes fit the schedule (portfolio.LoanSchedule.Valid) and the currency are checked by the portfolio service.
func (l *LoanInput) Normalize() error {
	if err := normalizeOwned(&l.Name, &l.Currency, &l.Share); err != nil {
		return err
	}
	if !amountIn(l.Amount, decimal.Zero, maxPropertyAmount) || !amountIn(l.Insurance, decimal.Zero, maxPropertyAmount) {
		return ErrPropertyAmountInvalid
	}
	if l.Amount, l.Insurance = l.Amount.Round(2), l.Insurance.Round(2); !l.Amount.IsPositive() {
		return ErrPropertyAmountInvalid
	}
	if !amountIn(l.Rate, decimal.Zero, hundred) {
		return ErrLoanRateInvalid
	}
	l.Rate = l.Rate.Round(4)
	if l.Months < 1 || l.Months > MaxLoanMonths {
		return ErrLoanMonthsInvalid
	}
	var ok bool
	if l.StartedOn, ok = normalizeDay(l.StartedOn, "2200-01-01"); !ok {
		return ErrPropertyDateInvalid
	}
	if l.ClosedOn, ok = normalizeOptionalDay(l.ClosedOn, l.StartedOn); !ok {
		return ErrPropertyDateInvalid
	}
	if l.Payment != nil {
		if !amountIn(*l.Payment, decimal.Zero, maxPropertyAmount) {
			return ErrLoanPaymentInvalid
		}
		payment := l.Payment.Round(2)
		if !payment.IsPositive() || payment.LessThan(l.Amount.Mul(l.MonthlyRate()).Round(2)) {
			return ErrLoanPaymentInvalid
		}
		l.Payment = &payment
	}
	return l.normalizeChanges()
}

func (l *LoanInput) normalizeChanges() error {
	if len(l.Changes) > MaxLoanChanges {
		return ErrLoanChangeInvalid
	}
	l.Changes = slices.Clone(l.Changes)
	for i := range l.Changes {
		c := &l.Changes[i]
		var ok bool
		if c.Date, ok = normalizeDay(c.Date, "2200-01-01"); !ok || c.Date < l.StartedOn || !amountIn(c.Repaid, decimal.Zero, maxPropertyAmount) {
			return ErrLoanChangeInvalid
		}
		c.Repaid = c.Repaid.Round(2)
		if c.Rate != nil {
			if !amountIn(*c.Rate, decimal.Zero, hundred) {
				return ErrLoanChangeInvalid
			}
			rate := c.Rate.Round(4)
			c.Rate = &rate
		}
		if c.Payment != nil {
			if !amountIn(*c.Payment, decimal.Zero, maxPropertyAmount) {
				return ErrLoanChangeInvalid
			}
			payment := c.Payment.Round(2)
			c.Payment, c.KeepPayment = &payment, false
		}
		if c.Repaid.IsZero() && c.Rate == nil && c.Payment == nil {
			return ErrLoanChangeInvalid
		}
	}
	slices.SortFunc(l.Changes, func(a, b LoanChange) int { return strings.Compare(a.Date, b.Date) })
	for i := 1; i < len(l.Changes); i++ {
		if l.Changes[i].Date == l.Changes[i-1].Date {
			return ErrLoanChangeInvalid
		}
	}
	return nil
}

// MonthlyRate is the rate of a month, as a ratio (1.2 % a year: 0.001)
func (l LoanInput) MonthlyRate() decimal.Decimal {
	return MonthlyRate(l.Rate)
}

// MonthlyRate converts a yearly rate in % into the ratio of a month
func MonthlyRate(yearly decimal.Decimal) decimal.Decimal {
	return yearly.Div(decimal.NewFromInt(1200))
}
