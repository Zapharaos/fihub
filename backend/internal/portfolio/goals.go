package portfolio

import (
	"math"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// goalSpread separates the cautious and optimistic returns from the central one, in points
	goalSpread = 2
	// maxSavingMonths is the number of complete months averaged by SuggestedSaving
	maxSavingMonths = 12
)

// GoalPlan is what a projection starts from. The amounts are in the money of today: the monthly saving follows the inflation.
type GoalPlan struct {
	Value, Target, Monthly decimal.Decimal
	From, To               time.Time
	ReturnRate, Inflation  decimal.Decimal // yearly, in %
}

// ProjectedPoint is the projected value on a day, in the money of today
type ProjectedPoint struct {
	Date                          time.Time
	Cautious, Central, Optimistic decimal.Decimal
}

// months returns the number of monthly savings until the target date: the complete months, at least one
func (p GoalPlan) months() int {
	n := (p.To.Year()-p.From.Year())*12 + int(p.To.Month()-p.From.Month())
	if addMonths(p.From, n).After(p.To) {
		n--
	}
	return max(n, 1)
}

// realRate returns the monthly rate of a yearly return once the inflation is removed; spread is in points
func (p GoalPlan) realRate(spread float64) float64 {
	yearly := (1 + (p.ReturnRate.InexactFloat64()+spread)/100) / (1 + p.Inflation.InexactFloat64()/100)
	return math.Pow(yearly, 1.0/12) - 1
}

// growth returns what 1 becomes after n months, and what 1 saved at the end of each month becomes
func growth(rate float64, n int) (float64, float64) {
	g := math.Pow(1+rate, float64(n))
	if math.Abs(rate) < 1e-12 {
		return g, float64(n)
	}
	return g, (g - 1) / rate
}

// Project returns the value of each month until the target date, in the three scenarios (nil when the date is not to come)
func (p GoalPlan) Project() []ProjectedPoint {
	if !p.To.After(p.From) {
		return nil
	}
	value, monthly, n := p.Value.InexactFloat64(), p.Monthly.InexactFloat64(), p.months()
	at := func(rate float64, i int) decimal.Decimal {
		g, saved := growth(rate, i)
		return decimal.NewFromFloat(value*g + monthly*saved).Round(2)
	}
	cautious, central, optimistic := p.realRate(-goalSpread), p.realRate(0), p.realRate(goalSpread)
	points := make([]ProjectedPoint, 0, n+1)
	for i := 0; i <= n; i++ {
		day := addMonths(p.From, i)
		if i == n {
			day = p.To
		}
		points = append(points, ProjectedPoint{Date: day, Cautious: at(cautious, i), Central: at(central, i), Optimistic: at(optimistic, i)})
	}
	return points
}

// Required returns the monthly saving which reaches the target in the central scenario, rounded up to the cent so that
// saving it is enough (false when the date is not to come)
func (p GoalPlan) Required() (decimal.Decimal, bool) {
	if !p.To.After(p.From) {
		return decimal.Zero, false
	}
	g, saved := growth(p.realRate(0), p.months())
	missing := (p.Target.InexactFloat64() - p.Value.InexactFloat64()*g) / saved
	// the noise of the floats must not add a cent
	return decimal.Max(decimal.Zero, decimal.NewFromFloat(missing).Round(6).RoundCeil(2)), true
}

// SavingFrom returns the first day of the snapshots needed by SuggestedSaving: the day before the first month
func SavingFrom(last time.Time) time.Time {
	return time.Date(last.Year(), last.Month()-maxSavingMonths, 0, 0, 0, 0, 0, time.UTC)
}

// SuggestedSaving returns the average net flow of the last complete months, at most 12 and at least 0. The month of the
// first snapshot is left out: it holds what the accounts were worth when they were added. False without a complete month.
func SuggestedSaving(snapshots []AccountSnapshot, last time.Time) (decimal.Decimal, bool) {
	if len(snapshots) == 0 {
		return decimal.Zero, false
	}
	first := snapshots[0].Date
	for _, s := range snapshots {
		if s.Date.Before(first) {
			first = s.Date
		}
	}
	from := time.Date(first.Year(), first.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	if oldest := SavingFrom(last).AddDate(0, 0, 1); from.Before(oldest) {
		from = oldest
	}
	to := time.Date(last.Year(), last.Month(), 1, 0, 0, 0, 0, time.UTC)
	if next := last.AddDate(0, 0, 1); next.Day() == 1 {
		to = next // the last month is complete
	}
	months := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
	if months < 1 {
		return decimal.Zero, false
	}
	total := decimal.Zero
	for _, s := range snapshots {
		if !s.Date.Before(from) && s.Date.Before(to) {
			total = total.Add(s.NetExternalFlow)
		}
	}
	return decimal.Max(decimal.Zero, total.Div(decimal.NewFromInt(int64(months))).Round(2)), true
}
