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
	loan models.Loan
	// Payment is the monthly payment of the whole loan, without the insurance
	Payment decimal.Decimal
	// days[i] is the day from which balances[i] is owed (0: the start, i: the i-th payment)
	days     []string
	balances []decimal.Decimal
}

// NewLoanSchedule computes the schedule of a valid loan (see models.LoanInput.Normalize). The last payment settles
// whatever is left.
func NewLoanSchedule(l models.Loan) LoanSchedule {
	s := LoanSchedule{loan: l, days: []string{l.StartedOn}, balances: []decimal.Decimal{l.Amount}}
	rate := l.MonthlyRate()
	switch {
	case l.Payment != nil:
		s.Payment = *l.Payment
	case rate.IsZero():
		s.Payment = l.Amount.Div(decimal.NewFromInt(int64(l.Months))).Round(2)
	default:
		growth := one
		for range l.Months {
			growth = growth.Mul(one.Add(rate)).Round(20)
		}
		s.Payment = l.Amount.Mul(rate).Mul(growth).Div(growth.Sub(one)).Round(2)
	}
	start, _ := models.ParseDay(l.StartedOn)
	balance := l.Amount
	for i := 1; i <= l.Months; i++ {
		balance = decimal.Max(decimal.Zero, balance.Add(balance.Mul(rate).Round(2)).Sub(s.Payment))
		if i == l.Months {
			balance = decimal.Zero
		}
		s.days = append(s.days, addMonths(start, i).Format(DateLayout))
		s.balances = append(s.balances, balance)
		if balance.IsZero() {
			break
		}
	}
	return s
}

// addMonths adds months to a day, kept within the month (January 31 + 1 month: the last day of February)
func addMonths(day time.Time, months int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day.Day(), last)-1)
}

// EndsOn returns the day of the last payment
func (s LoanSchedule) EndsOn() string {
	return s.days[len(s.days)-1]
}

// Remaining returns the share of the user in what is left to repay on a day (YYYY-MM-DD), in the currency of the loan
func (s LoanSchedule) Remaining(day string) decimal.Decimal {
	if day < s.loan.StartedOn || (s.loan.ClosedOn != nil && day >= *s.loan.ClosedOn) {
		return decimal.Zero
	}
	i := len(s.days) - 1
	for s.days[i] > day {
		i--
	}
	return s.balances[i].Mul(s.loan.Share).Div(percentBase)
}
