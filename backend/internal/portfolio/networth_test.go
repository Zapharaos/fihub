package portfolio

import (
	"testing"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestPropertyValue(t *testing.T) {
	sold := "2024-01-01"
	p := models.Property{PropertyInput: models.PropertyInput{PurchasedOn: "2020-06-15", PurchasePrice: dec("200000"), Fees: dec("15000"),
		Share: dec("50"), SoldOn: &sold, Valuations: []models.PropertyValuation{{Date: "2021-01-01", Value: dec("220000")}, {Date: "2022-01-01", Value: dec("210000")}}}}
	for day, want := range map[string]string{
		"2020-06-14": "0", "2020-06-15": "100000", "2020-12-31": "100000", "2021-01-01": "110000", "2021-12-31": "110000",
		"2023-12-31": "105000", "2024-01-01": "0",
	} {
		assertDec(t, want, PropertyValue(p, day), day)
	}
}

func TestLoanSchedule(t *testing.T) {
	payment, closed := dec("1000"), "2021-02-01"
	loan := func(amount, rate, start string, months int) models.Loan {
		return models.Loan{LoanInput: models.LoanInput{Amount: dec(amount), Rate: dec(rate), StartedOn: start, Months: months, Share: dec("100")}}
	}

	// 200 000 at 1.2 % over 20 years: usual annuity
	s := NewLoanSchedule(loan("200000", "1.2", "2020-06-15", 240))
	assertDec(t, "937.74", s.Payment("2020-01-01"))
	assert.Equal(t, "2040-06-15", s.EndsOn())
	assertDec(t, "0", s.Remaining("2020-06-14"), "not lent yet")
	assertDec(t, "200000", s.Remaining("2020-07-14"))
	assertDec(t, "199262.26", s.Remaining("2020-07-15"), "200 of interest, 737.74 of capital")
	assert.True(t, s.Remaining("2040-06-14").IsPositive())
	assertDec(t, "0", s.Remaining("2040-06-15"))

	// no interest, a start at the end of a month, an amount which does not divide
	s = NewLoanSchedule(loan("1000", "0", "2024-01-31", 3))
	assertDec(t, "333.33", s.Payment("2020-01-01"))
	assertDec(t, "1000", s.Remaining("2024-02-28"))
	assertDec(t, "666.67", s.Remaining("2024-02-29"))
	assertDec(t, "333.34", s.Remaining("2024-03-31"))
	assertDec(t, "0", s.Remaining("2024-04-30"), "the last payment settles the rest")

	// payment entered: the interest only (repaid at the end), then one that ends sooner
	l := loan("100000", "12", "2020-01-01", 24)
	l.Payment = &payment
	s = NewLoanSchedule(l)
	assertDec(t, "100000", s.Remaining("2021-12-31"))
	assertDec(t, "0", s.Remaining("2022-01-01"))
	l = loan("2500", "0", "2020-01-01", 24)
	l.Payment = &payment
	s = NewLoanSchedule(l)
	assert.Equal(t, "2020-04-01", s.EndsOn())
	assertDec(t, "0", s.Remaining("2020-04-01"))

	// share and early repayment
	l = loan("1200", "0", "2021-01-01", 12)
	l.Share, l.ClosedOn = dec("50"), &closed
	s = NewLoanSchedule(l)
	assertDec(t, "600", s.Remaining("2021-01-31"))
	assertDec(t, "0", s.Remaining("2021-02-01"))
}

func TestLoanScheduleChanges(t *testing.T) {
	ptr := func(s string) *decimal.Decimal { d := dec(s); return &d }
	schedule := func(amount, rate string, months int, payment *decimal.Decimal, changes ...models.LoanChange) LoanSchedule {
		return NewLoanSchedule(models.Loan{LoanInput: models.LoanInput{Amount: dec(amount), Rate: dec(rate), StartedOn: "2020-01-15", Months: months,
			Payment: payment, Share: dec("100"), Changes: changes}})
	}

	// 1200 over 12 months without interest, 600 repaid after 3 payments: 900 - 600 = 300 left
	s := schedule("1200", "0", 12, nil, models.LoanChange{Date: "2020-05-01", Repaid: dec("600")})
	assert.True(t, s.Valid())
	assertDec(t, "900", s.Remaining("2020-04-30"))
	assertDec(t, "300", s.Remaining("2020-05-01"))
	assertDec(t, "100", s.Payment("2020-04-30"))
	assertDec(t, "33.33", s.Payment("2020-05-01"))
	assert.Equal(t, "2021-01-15", s.EndsOn(), "same end")
	s = schedule("1200", "0", 12, nil, models.LoanChange{Date: "2020-04-15", Repaid: dec("600"), KeepPayment: true})
	assertDec(t, "300", s.Remaining("2020-04-15"), "after the payment of the day")
	assertDec(t, "100", s.Payment("2020-05-15"))
	assert.Equal(t, "2020-07-15", s.EndsOn(), "ends sooner")
	// a second change keeps the end moved by the first one
	s = schedule("1200", "0", 12, nil, models.LoanChange{Date: "2020-04-15", Repaid: dec("600"), KeepPayment: true},
		models.LoanChange{Date: "2020-05-15", Repaid: dec("100")})
	assertDec(t, "50", s.Payment("2020-05-15"))
	assert.Equal(t, "2020-07-15", s.EndsOn())

	// new rate: 200 000 at 1.2 % over 20 years is 199 262.26 after a payment, repaid in 239 others at 2.4 %
	rise := models.LoanChange{Date: "2020-02-15", Rate: ptr("2.4")}
	s = schedule("200000", "1.2", 240, nil, rise)
	assert.True(t, s.Valid())
	assertDec(t, "1049.63", s.Payment("2020-02-15"))
	assertDec(t, "198611.15", s.Remaining("2020-03-15"), "398.52 of interest")
	assert.Equal(t, "2040-01-15", s.EndsOn())
	rise.KeepPayment = true
	s = schedule("200000", "1.2", 240, nil, rise)
	assertDec(t, "937.74", s.Payment("2030-01-01"))
	assert.Greater(t, s.EndsOn(), "2040-01-15", "the same payment takes longer")
	assert.True(t, s.Valid())
	rise.KeepPayment, rise.Payment = false, ptr("1500")
	s = schedule("200000", "1.2", 240, nil, rise)
	assertDec(t, "1500", s.Payment("2025-01-01"))
	assert.Less(t, s.EndsOn(), "2040-01-15")

	// interest only: it stays so, on what is left
	for _, keep := range []bool{false, true} {
		s = schedule("100000", "12", 24, ptr("1000"), models.LoanChange{Date: "2020-06-01", Repaid: dec("40000"), KeepPayment: keep})
		assert.True(t, s.Valid())
		assertDec(t, "600", s.Payment("2020-06-01"))
		assertDec(t, "60000", s.Remaining("2022-01-14"))
		assert.Equal(t, "2022-01-15", s.EndsOn())
	}

	// everything repaid
	s = schedule("1200", "0", 12, nil, models.LoanChange{Date: "2020-04-20", Repaid: dec("900")})
	assert.True(t, s.Valid())
	assert.Equal(t, "2020-04-20", s.EndsOn())

	for name, c := range map[string]models.LoanChange{
		"more than owed":     {Date: "2020-04-20", Repaid: dec("900.01")},
		"after the end":      {Date: "2021-01-15", Repaid: dec("1")},
		"interest not paid":  {Date: "2020-04-20", Rate: ptr("50"), Payment: ptr("37.49")},
		"never repaid":       {Date: "2020-04-20", Rate: ptr("50"), Payment: ptr("0")},
		"more than 50 years": {Date: "2020-04-20", Payment: ptr("1")},
	} {
		assert.False(t, schedule("1200", "0", 12, nil, c).Valid(), name)
	}
}
