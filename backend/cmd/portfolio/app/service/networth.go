package service

import (
	"context"
	"errors"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ErrRateUnavailable is returned when a property or a loan cannot be converted: a wrong total would be worse
var ErrRateUnavailable = errors.New("exchange-rate-unavailable")

// estate are the properties and loans of a user, with what is needed to value them in the base currency
type estate struct {
	base       string
	properties []models.Property
	loans      []models.Loan
	schedules  []portfolio.LoanSchedule
	rates      *portfolio.MarketData
}

func loadEstate(ctx context.Context, userID uuid.UUID, base string) (*estate, error) {
	h := &estate{base: base, rates: portfolio.NewMarketData()}
	var err error
	if h.properties, err = repositories.PropertiesR().ListProperties(ctx, userID); err != nil {
		return nil, internal(err, "Failed to get the properties")
	}
	if h.loans, err = repositories.PropertiesR().ListLoans(ctx, userID); err != nil {
		return nil, internal(err, "Failed to get the loans")
	}
	for _, l := range h.loans {
		h.schedules = append(h.schedules, portfolio.NewLoanSchedule(l))
	}
	return h, nil
}

// loadRates loads the rates of the currencies used, on some days. A day before the first rate known takes that one.
func (s *Service) loadRates(ctx context.Context, h *estate, days []time.Time) error {
	currencies := map[string]bool{}
	for _, p := range h.properties {
		currencies[p.Currency] = true
	}
	for _, l := range h.loans {
		currencies[l.Currency] = true
	}
	delete(currencies, h.base)
	for currency := range currencies {
		rates := map[string]decimal.Decimal{}
		if service := s.fx(); service != nil {
			var err error
			if rates, err = service.Rates(ctx, currency, h.base, days); err != nil {
				return internal(err, "Failed to get the exchange rates")
			}
		}
		if len(rates) == 0 {
			return status.Error(codes.Unavailable, ErrRateUnavailable.Error())
		}
		for value, rate := range rates {
			if day, err := models.ParseDay(value); err == nil {
				h.rates.AddRate(currency, h.base, day, rate)
			}
		}
	}
	return nil
}

func (h *estate) convert(value decimal.Decimal, currency string, day time.Time) decimal.Decimal {
	rate, _ := h.rates.Rate(currency, h.base, day) // loadRates checked that it is known
	return value.Mul(rate)
}

func (h *estate) propertyValue(i int, day time.Time) decimal.Decimal {
	return h.convert(portfolio.PropertyValue(h.properties[i], dayString(day)), h.properties[i].Currency, day)
}

func (h *estate) remaining(i int, day time.Time) decimal.Decimal {
	return h.convert(h.schedules[i].Remaining(dayString(day)), h.loans[i].Currency, day)
}

// first returns the day of the first purchase or loan (nil: none, or only loans to come)
func (h *estate) first(today time.Time) *time.Time {
	first := dayString(today)
	found := false
	for _, p := range h.properties {
		first, found = min(first, p.PurchasedOn), true
	}
	for _, l := range h.loans {
		if l.StartedOn <= first {
			first, found = l.StartedOn, true
		}
	}
	day, err := models.ParseDay(first)
	if !found || err != nil {
		return nil
	}
	return &day
}

// GetProperties implements the GetProperties RPC method: the properties and loans with their figures of today. Without
// exchange rate the figures are left empty: what the user entered can still be edited and exported.
func (s *Service) GetProperties(ctx context.Context, req *portfoliopb.GetPropertiesRequest) (*portfoliopb.GetPropertiesResponse, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	base, err := repositories.R().BaseCurrency(ctx, userID)
	if err != nil {
		return nil, internal(err, "Failed to get the base currency")
	}
	h, err := loadEstate(ctx, userID, base)
	if err != nil {
		return nil, err
	}
	today := portfolio.Day(s.now())
	figure := amount
	if err := s.loadRates(ctx, h, []time.Time{today}); status.Code(err) == codes.Unavailable {
		figure = func(decimal.Decimal) string { return "" }
	} else if err != nil {
		return nil, err
	}
	response := &portfoliopb.GetPropertiesResponse{BaseCurrency: base}
	debts := map[uuid.UUID]decimal.Decimal{}
	for i, l := range h.loans {
		remaining := h.remaining(i, today)
		if l.PropertyID != nil {
			debts[*l.PropertyID] = debts[*l.PropertyID].Add(remaining)
		}
		response.Loans = append(response.Loans, &portfoliopb.LoanDetail{Loan: mappers.LoanToProto(l), Remaining: figure(remaining),
			MonthlyPayment: amount(h.schedules[i].Payment(dayString(today))), EndsOn: h.schedules[i].EndsOn()})
	}
	for i, p := range h.properties {
		value := h.propertyValue(i, today)
		response.Properties = append(response.Properties, &portfoliopb.PropertyDetail{Property: mappers.PropertyToProto(p), Value: figure(value),
			Debt: figure(debts[p.ID]), Equity: figure(value.Sub(debts[p.ID]))})
	}
	return response, nil
}

// propertyFailed converts the error of a write
func propertyFailed(err error, message string) error {
	if errors.Is(err, models.ErrPropertyNotFound) || errors.Is(err, models.ErrLoanNotFound) {
		return status.Error(codes.NotFound, err.Error())
	}
	return internal(err, message)
}

// SaveProperty implements the SaveProperty RPC method: creates a property (no id) or replaces it
func (s *Service) SaveProperty(ctx context.Context, req *portfoliopb.SavePropertyRequest) (*portfoliopb.Property, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	property, err := mappers.PropertyFromProto(req.GetProperty())
	if err != nil {
		return nil, invalid(err)
	}
	if err := property.Normalize(s.now()); err != nil {
		return nil, invalid(err)
	}
	if !portfolio.IsFiat(property.Currency) {
		return nil, invalid(models.ErrPropertyCurrencyInvalid)
	}
	if property.ID == uuid.Nil {
		existing, err := repositories.PropertiesR().ListProperties(ctx, userID)
		if err != nil {
			return nil, internal(err, "Failed to get the properties")
		}
		if len(existing) >= models.MaxProperties {
			return nil, invalid(models.ErrPropertyLimit)
		}
	}
	if property.ID, err = repositories.PropertiesR().SaveProperty(ctx, userID, property); err != nil {
		return nil, propertyFailed(err, "Failed to save the property")
	}
	return mappers.PropertyToProto(property), nil
}

// DeleteProperty implements the DeleteProperty RPC method: its loans are kept
func (s *Service) DeleteProperty(ctx context.Context, req *portfoliopb.DeletePropertyRequest) (*portfoliopb.DeletePropertyResponse, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, invalid(models.ErrPropertyInvalid)
	}
	if err := repositories.PropertiesR().DeleteProperty(ctx, userID, id); err != nil {
		return nil, propertyFailed(err, "Failed to delete the property")
	}
	return &portfoliopb.DeletePropertyResponse{}, nil
}

// SaveLoan implements the SaveLoan RPC method: creates a loan (no id) or replaces it
func (s *Service) SaveLoan(ctx context.Context, req *portfoliopb.SaveLoanRequest) (*portfoliopb.Loan, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	loan, err := mappers.LoanFromProto(req.GetLoan())
	if err != nil {
		return nil, invalid(err)
	}
	if err := loan.Normalize(); err != nil {
		return nil, invalid(err)
	}
	if !portfolio.IsFiat(loan.Currency) {
		return nil, invalid(models.ErrPropertyCurrencyInvalid)
	}
	if len(loan.Changes) > 0 && !portfolio.NewLoanSchedule(loan).Valid() {
		return nil, invalid(models.ErrLoanChangeInvalid)
	}
	if loan.ID == uuid.Nil {
		existing, err := repositories.PropertiesR().ListLoans(ctx, userID)
		if err != nil {
			return nil, internal(err, "Failed to get the loans")
		}
		if len(existing) >= models.MaxProperties {
			return nil, invalid(models.ErrPropertyLimit)
		}
	}
	if loan.ID, err = repositories.PropertiesR().SaveLoan(ctx, userID, loan); err != nil {
		return nil, propertyFailed(err, "Failed to save the loan")
	}
	return mappers.LoanToProto(loan), nil
}

// DeleteLoan implements the DeleteLoan RPC method
func (s *Service) DeleteLoan(ctx context.Context, req *portfoliopb.DeleteLoanRequest) (*portfoliopb.DeleteLoanResponse, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, invalid(models.ErrLoanInvalid)
	}
	if err := repositories.PropertiesR().DeleteLoan(ctx, userID, id); err != nil {
		return nil, propertyFailed(err, "Failed to delete the loan")
	}
	return &portfoliopb.DeleteLoanResponse{}, nil
}

// GetNetWorth implements the GetNetWorth RPC method: accounts + property − loans over time. It starts with the first
// snapshot, purchase or loan, and ends with the last snapshot (today without any).
func (s *Service) GetNetWorth(ctx context.Context, req *portfoliopb.GetNetWorthRequest) (*portfoliopb.GetNetWorthResponse, error) {
	granularity, err := validGranularity(req.GetGranularity())
	if err != nil {
		return nil, err
	}
	from, err := parseDay(req.GetFrom())
	if err != nil {
		return nil, err
	}
	to, err := parseDay(req.GetTo())
	if err != nil {
		return nil, err
	}
	if from != nil && to != nil && from.After(*to) {
		return nil, invalid(ErrDateInvalid)
	}
	sc, err := s.scope(ctx, req.GetUserId(), nil, false)
	if err != nil {
		return nil, err
	}
	h, err := loadEstate(ctx, sc.userID, sc.base)
	if err != nil {
		return nil, err
	}
	response := &portfoliopb.GetNetWorthResponse{BaseCurrency: sc.base, HasProperty: len(h.properties)+len(h.loans) > 0}

	end := portfolio.Day(s.now())
	start := h.first(end)
	if !sc.empty() {
		end = *sc.last
		if start == nil || sc.first.Before(*start) {
			start = sc.first
		}
	}
	if start == nil {
		return response, nil
	}
	if to != nil && to.Before(end) {
		end = *to
	}
	if from != nil && from.After(*start) {
		start = from
	}
	var days []time.Time
	for d := *start; !d.After(end); d = d.AddDate(0, 0, 1) {
		days = append(days, d)
	}
	if len(days) == 0 {
		return response, nil
	}
	kept := make([]time.Time, 0, len(days))
	for _, i := range keep(days, granularity) {
		kept = append(kept, days[i])
	}
	if err := s.loadRates(ctx, h, kept); err != nil {
		return nil, err
	}
	snapshots, err := repositories.R().AccountSnapshots(ctx, sc.filter(*start, end))
	if err != nil {
		return nil, internal(err, "Failed to get the account snapshots")
	}
	financial := map[time.Time]decimal.Decimal{}
	for _, a := range snapshots {
		financial[a.Date] = financial[a.Date].Add(a.MarketValue)
	}
	for _, day := range kept {
		property, debt := decimal.Zero, decimal.Zero
		for i := range h.properties {
			property = property.Add(h.propertyValue(i, day))
		}
		for i := range h.loans {
			debt = debt.Add(h.remaining(i, day))
		}
		response.Points = append(response.Points, &portfoliopb.NetWorthPoint{Date: dayString(day), Financial: amount(financial[day]),
			Property: amount(property), Debt: amount(debt), NetWorth: amount(financial[day].Add(property).Sub(debt))})
	}
	return response, nil
}
