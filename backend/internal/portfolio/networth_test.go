package portfolio

import (
	"testing"

	"github.com/Zapharaos/fihub-backend/internal/models"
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
	assertDec(t, "937.74", s.Payment)
	assert.Equal(t, "2040-06-15", s.EndsOn())
	assertDec(t, "0", s.Remaining("2020-06-14"), "not lent yet")
	assertDec(t, "200000", s.Remaining("2020-07-14"))
	assertDec(t, "199262.26", s.Remaining("2020-07-15"), "200 of interest, 737.74 of capital")
	assert.True(t, s.Remaining("2040-06-14").IsPositive())
	assertDec(t, "0", s.Remaining("2040-06-15"))

	// no interest, a start at the end of a month, an amount which does not divide
	s = NewLoanSchedule(loan("1000", "0", "2024-01-31", 3))
	assertDec(t, "333.33", s.Payment)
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
