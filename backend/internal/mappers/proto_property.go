package mappers

import (
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// boundedAmount writes an amount, or nothing when it is out of bounds: writing out "1e999999999" would take
// gigabytes, and the portfolio service refuses an empty amount
func boundedAmount(d decimal.Decimal) string {
	if !models.AmountInBounds(d) {
		return ""
	}
	return d.String()
}

// amountParser keeps the first error of a list of amounts
type amountParser struct{ err error }

func (p *amountParser) parse(value string) decimal.Decimal {
	d, err := models.ParseAmount(value)
	if err != nil && p.err == nil {
		p.err = models.ErrPropertyAmountInvalid
	}
	return d
}

func (p *amountParser) parseOptional(value *string) *decimal.Decimal {
	if value == nil {
		return nil
	}
	d := p.parse(*value)
	return &d
}

func optionalAmount(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	value := boundedAmount(*d)
	return &value
}

func idToProto(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

// PropertyToProto converts a property
func PropertyToProto(p models.Property) *portfoliopb.Property {
	out := &portfoliopb.Property{Id: idToProto(p.ID), Name: p.Name, Currency: p.Currency, PurchasedOn: p.PurchasedOn,
		PurchasePrice: boundedAmount(p.PurchasePrice), Fees: boundedAmount(p.Fees), Share: boundedAmount(p.Share), SoldOn: p.SoldOn}
	for _, v := range p.Valuations {
		out.Valuations = append(out.Valuations, &portfoliopb.PropertyValuation{Date: v.Date, Value: boundedAmount(v.Value)})
	}
	return out
}

// PropertyFromProto converts a property (ErrPropertyAmountInvalid when an amount cannot be read)
func PropertyFromProto(p *portfoliopb.Property) (models.Property, error) {
	var amounts amountParser
	out := models.Property{ID: parseUUIDOrNil(p.GetId()), PropertyInput: models.PropertyInput{
		Name: p.GetName(), Currency: p.GetCurrency(), PurchasedOn: p.GetPurchasedOn(), PurchasePrice: amounts.parse(p.GetPurchasePrice()),
		Fees: amounts.parse(p.GetFees()), Share: amounts.parse(p.GetShare()), SoldOn: p.SoldOn, Valuations: []models.PropertyValuation{},
	}}
	for _, v := range p.GetValuations() {
		out.Valuations = append(out.Valuations, models.PropertyValuation{Date: v.GetDate(), Value: amounts.parse(v.GetValue())})
	}
	return out, amounts.err
}

// LoanToProto converts a loan
func LoanToProto(l models.Loan) *portfoliopb.Loan {
	out := &portfoliopb.Loan{Id: idToProto(l.ID), Name: l.Name, Currency: l.Currency, Amount: boundedAmount(l.Amount), Rate: boundedAmount(l.Rate),
		StartedOn: l.StartedOn, Months: int32(min(max(l.Months, 0), models.MaxLoanMonths+1)), Insurance: boundedAmount(l.Insurance),
		Share: boundedAmount(l.Share), ClosedOn: l.ClosedOn}
	if l.PropertyID != nil {
		id := l.PropertyID.String()
		out.PropertyId = &id
	}
	out.Payment = optionalAmount(l.Payment)
	for _, c := range l.Changes {
		out.Changes = append(out.Changes, &portfoliopb.LoanChange{Date: c.Date, Repaid: boundedAmount(c.Repaid), Rate: optionalAmount(c.Rate),
			Payment: optionalAmount(c.Payment), KeepPayment: c.KeepPayment})
	}
	return out
}

// LoanFromProto converts a loan (ErrPropertyAmountInvalid when an amount cannot be read)
func LoanFromProto(l *portfoliopb.Loan) (models.Loan, error) {
	var amounts amountParser
	out := models.Loan{ID: parseUUIDOrNil(l.GetId()), LoanInput: models.LoanInput{
		Name: l.GetName(), Currency: l.GetCurrency(), Amount: amounts.parse(l.GetAmount()), Rate: amounts.parse(l.GetRate()),
		StartedOn: l.GetStartedOn(), Months: int(l.GetMonths()), Insurance: amounts.parse(l.GetInsurance()), Share: amounts.parse(l.GetShare()),
		ClosedOn: l.ClosedOn, Changes: []models.LoanChange{},
	}}
	if l.PropertyId != nil {
		id := parseUUIDOrNil(l.GetPropertyId())
		out.PropertyID = &id
	}
	out.Payment = amounts.parseOptional(l.Payment)
	for _, c := range l.GetChanges() {
		out.Changes = append(out.Changes, models.LoanChange{Date: c.GetDate(), Repaid: amounts.parse(c.GetRepaid()), Rate: amounts.parseOptional(c.Rate),
			Payment: amounts.parseOptional(c.Payment), KeepPayment: c.GetKeepPayment()})
	}
	return out, amounts.err
}

// PropertiesFromProto converts the properties and loans of a user
func PropertiesFromProto(r *portfoliopb.GetPropertiesResponse) models.Properties {
	out := models.Properties{BaseCurrency: r.GetBaseCurrency(), Properties: []models.PropertyDetail{}, Loans: []models.LoanDetail{}}
	for _, p := range r.GetProperties() {
		property, _ := PropertyFromProto(p.GetProperty())
		out.Properties = append(out.Properties, models.PropertyDetail{Property: property, Value: p.GetValue(), Debt: p.GetDebt(), Equity: p.GetEquity()})
	}
	for _, l := range r.GetLoans() {
		loan, _ := LoanFromProto(l.GetLoan())
		out.Loans = append(out.Loans, models.LoanDetail{Loan: loan, Remaining: l.GetRemaining(), MonthlyPayment: l.GetMonthlyPayment(), EndsOn: l.GetEndsOn()})
	}
	return out
}

// NetWorthFromProto converts the net worth over time
func NetWorthFromProto(r *portfoliopb.GetNetWorthResponse) models.NetWorth {
	out := models.NetWorth{BaseCurrency: r.GetBaseCurrency(), HasProperty: r.GetHasProperty(), Points: []models.NetWorthPoint{}}
	for _, p := range r.GetPoints() {
		out.Points = append(out.Points, models.NetWorthPoint{Date: p.GetDate(), Financial: p.GetFinancial(), Property: p.GetProperty(),
			Debt: p.GetDebt(), NetWorth: p.GetNetWorth()})
	}
	return out
}
