package models

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPropertyNormalize(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	d := decimal.RequireFromString
	valid := func() PropertyInput {
		return PropertyInput{Name: " Flat ", Currency: "eur", PurchasedOn: "2020-01-15", PurchasePrice: d("200000"), Share: d("50"),
			Valuations: []PropertyValuation{{"2025-01-01", d("250000")}, {"2022-01-01", d("220000.555")}}}
	}
	p := valid()
	require.NoError(t, p.Normalize(now))
	assert.Equal(t, "Flat", p.Name)
	assert.Equal(t, "EUR", p.Currency)
	assert.Equal(t, "2022-01-01", p.Valuations[0].Date, "sorted")
	assert.Equal(t, "220000.56", p.Valuations[0].Value.String())

	empty, early := "", "2020-01-14"
	for name, tt := range map[string]struct {
		change func(p *PropertyInput)
		want   error
	}{
		"no sale":          {func(p *PropertyInput) { p.SoldOn = &empty }, nil},
		"no name":          {func(p *PropertyInput) { p.Name = " " }, ErrPropertyNameInvalid},
		"no share":         {func(p *PropertyInput) { p.Share = decimal.Zero }, ErrPropertyShareInvalid},
		"share rounded":    {func(p *PropertyInput) { p.Share = d("0.001") }, ErrPropertyShareInvalid},
		"share above 100":  {func(p *PropertyInput) { p.Share = d("101") }, ErrPropertyShareInvalid},
		"negative price":   {func(p *PropertyInput) { p.PurchasePrice = d("-1") }, ErrPropertyAmountInvalid},
		"huge exponent":    {func(p *PropertyInput) { p.Fees = decimal.New(1, 999999999) }, ErrPropertyAmountInvalid},
		"future purchase":  {func(p *PropertyInput) { p.PurchasedOn = "2026-06-02" }, ErrPropertyDateInvalid},
		"sold too early":   {func(p *PropertyInput) { p.SoldOn = &early }, ErrPropertyDateInvalid},
		"valued too early": {func(p *PropertyInput) { p.Valuations[0].Date = early }, ErrPropertyValuationInvalid},
		"valued twice":     {func(p *PropertyInput) { p.Valuations[0].Date = "2022-01-01" }, ErrPropertyValuationInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			p := valid()
			tt.change(&p)
			assert.ErrorIs(t, p.Normalize(now), tt.want)
		})
	}
}

func TestLoanNormalize(t *testing.T) {
	d := decimal.RequireFromString
	interest, tooLow, rate, early := d("1000"), d("999.99"), d("1.5"), "2019-12-31"
	for name, tt := range map[string]struct {
		change func(l *LoanInput)
		want   error
	}{
		"computed payment": {func(*LoanInput) {}, nil},
		"interest only":    {func(l *LoanInput) { l.Payment = &interest }, nil},
		"below interest":   {func(l *LoanInput) { l.Payment = &tooLow }, ErrLoanPaymentInvalid},
		"no amount":        {func(l *LoanInput) { l.Amount = decimal.Zero }, ErrPropertyAmountInvalid},
		"negative rate":    {func(l *LoanInput) { l.Rate = d("-1") }, ErrLoanRateInvalid},
		"no duration":      {func(l *LoanInput) { l.Months = 0 }, ErrLoanMonthsInvalid},
		"too long":         {func(l *LoanInput) { l.Months = 601 }, ErrLoanMonthsInvalid},
		"no start":         {func(l *LoanInput) { l.StartedOn = "" }, ErrPropertyDateInvalid},
		"changes": {func(l *LoanInput) {
			l.Changes = []LoanChange{{Date: "2022-01-01", Repaid: d("5")}, {Date: "2021-01-01", Rate: &rate}}
		}, nil},
		"change too early":  {func(l *LoanInput) { l.Changes = []LoanChange{{Date: early, Repaid: d("5")}} }, ErrLoanChangeInvalid},
		"change of nothing": {func(l *LoanInput) { l.Changes = []LoanChange{{Date: "2021-01-01", KeepPayment: true}} }, ErrLoanChangeInvalid},
		"changed rate":      {func(l *LoanInput) { l.Changes = []LoanChange{{Date: "2021-01-01", Rate: &interest}} }, ErrLoanChangeInvalid},
		"changed twice": {func(l *LoanInput) {
			l.Changes = []LoanChange{{Date: "2021-01-01", Repaid: d("5")}, {Date: "2021-01-01", Rate: &rate}}
		}, ErrLoanChangeInvalid},
		"closed too early": {func(l *LoanInput) { l.ClosedOn = &early }, ErrPropertyDateInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			l := LoanInput{Name: "Mortgage", Currency: "EUR", Amount: d("100000"), Rate: d("12"), StartedOn: "2020-01-01", Months: 240, Share: d("100")}
			tt.change(&l)
			assert.ErrorIs(t, l.Normalize(), tt.want)
		})
	}
}
