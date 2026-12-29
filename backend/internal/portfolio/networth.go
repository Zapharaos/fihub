package portfolio

import (
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/shopspring/decimal"
)

var one, percentBase = decimal.NewFromInt(1), decimal.NewFromInt(100)

// PropertyValue returns the share of the user in the value of a property on a day (YYYY-MM-DD), in its currency: the
// last valuation known, else the purchase price. 0 before the purchase and from the sale. The valuations are sorted.
func PropertyValue(p models.Property, day string) decimal.Decimal {
	if day < p.PurchasedOn || (p.SoldOn != nil && day >= *p.SoldOn) {
		return decimal.Zero
	}
	value := p.PurchasePrice
	for _, v := range p.Valuations {
		if v.Date > day {
			break
		}
		value = v.Value
	}
	return value.Mul(p.Share).Div(percentBase)
}

// LoanSchedule is the repayment schedule of a loan
type LoanSchedule struct {
	loan  models.Loan
	steps []loanStep
	valid bool
}

// loanStep is what is owed from a day, once the payment or the change of that day is made
type loanStep struct {
	day              string
	balance, payment decimal.Decimal
}

// NewLoanSchedule computes the schedule of a loan accepted by models.LoanInput.Normalize.
// shortcut: a change counts from the payment before it, so the interest of its month is off by a few days; split that
// month if the balance must match the one of the bank to the cent
func NewLoanSchedule(l models.Loan) LoanSchedule {
	s := LoanSchedule{loan: l}
	balance, rate, end := l.Amount, l.MonthlyRate(), l.Months
	payment := annuity(balance, rate, end)
	if l.Payment != nil {
		payment = *l.Payment
	}
	// the last payment settles whatever is left, unless a change left the end open
	open := false
	start, _ := models.ParseDay(l.StartedOn)
	changes := l.Changes
	s.steps = append(s.steps, loanStep{l.StartedOn, balance, payment})
	for i := 0; i < end && balance.IsPositive(); i++ {
		next := addMonths(start, i+1).Format(DateLayout)
		for ; len(changes) > 0 && changes[0].Date < next && balance.IsPositive(); changes = changes[1:] {
			c := changes[0]
			left := paymentsLeft(balance, rate, payment, end-i)
			interestOnly := !rate.IsZero() && !payment.GreaterThan(interest(balance, rate))
			if balance = balance.Sub(c.Repaid); balance.IsNegative() {
				return s
			}
			if c.Rate != nil {
				rate = models.MonthlyRate(*c.Rate)
			}
			switch {
			case c.Payment != nil:
				payment = *c.Payment
				interestOnly = payment.Equal(interest(balance, rate))
				end, open = models.MaxLoanMonths, true
			case interestOnly:
				payment = interest(balance, rate)
			case c.KeepPayment:
				end, open = models.MaxLoanMonths, true
			default:
				payment = annuity(balance, rate, left)
			}
			if !open || interestOnly {
				end, open = i+left, false
			}
			s.steps = append(s.steps, loanStep{c.Date, balance, payment})
		}
		if balance.IsZero() {
			break
		}
		due := interest(balance, rate)
		if payment.LessThan(due) || (open && payment.Equal(due)) {
			return s // never repaid
		}
		balance = decimal.Max(decimal.Zero, balance.Add(due).Sub(payment))
		if i+1 == end && !open {
			balance = decimal.Zero
		}
		s.steps = append(s.steps, loanStep{next, balance, payment})
	}
	s.valid = balance.IsZero() && len(changes) == 0
	return s
}

func interest(balance, rate decimal.Decimal) decimal.Decimal {
	return balance.Mul(rate).Round(2)
}

// annuity returns the constant payment which repays an amount in some months
func annuity(amount, rate decimal.Decimal, months int) decimal.Decimal {
	if rate.IsZero() {
		return amount.Div(decimal.NewFromInt(int64(months))).Round(2)
	}
	growth := one
	for range months {
		growth = growth.Mul(one.Add(rate)).Round(20)
	}
	return amount.Mul(rate).Mul(growth).Div(growth.Sub(one)).Round(2)
}

// paymentsLeft returns the number of payments which repay a balance, at most limit
func paymentsLeft(balance, rate, payment decimal.Decimal, limit int) int {
	n := 0
	for n < limit && balance.IsPositive() {
		balance = balance.Add(interest(balance, rate)).Sub(payment)
		n++
	}
	return n
}

// addMonths adds months to a day, kept within the month (January 31 + 1 month: the last day of February)
func addMonths(day time.Time, months int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day.Day(), last)-1)
}

// Valid tells whether the changes fit the loan: made before its end, no more than what is owed, and payments which
// repay it within models.MaxLoanMonths
func (s LoanSchedule) Valid() bool {
	return s.valid
}

// EndsOn returns the day of the last payment
func (s LoanSchedule) EndsOn() string {
	return s.steps[len(s.steps)-1].day
}

// Payment returns the monthly payment of the whole loan on a day, without the insurance
func (s LoanSchedule) Payment(day string) decimal.Decimal {
	return s.step(day).payment
}

// Remaining returns the share of the user in what is left to repay on a day (YYYY-MM-DD), in the currency of the loan
func (s LoanSchedule) Remaining(day string) decimal.Decimal {
	if day < s.loan.StartedOn || (s.loan.ClosedOn != nil && day >= *s.loan.ClosedOn) {
		return decimal.Zero
	}
	return s.step(day).balance.Mul(s.loan.Share).Div(percentBase)
}

// step returns the last step until a day (the first one before the start)
func (s LoanSchedule) step(day string) loanStep {
	i := len(s.steps) - 1
	for i > 0 && s.steps[i].day > day {
		i--
	}
	return s.steps[i]
}
