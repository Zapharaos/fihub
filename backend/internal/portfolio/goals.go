package portfolio

import (
	"time"

	"github.com/shopspring/decimal"
)

const (
	// goalHistoryMonths is the history shown before the start of a goal, and averaged while the goal is too recent
	goalHistoryMonths = 12
	// goalMinMonths is the number of complete months since the start needed to average only them
	goalMinMonths = 3
	// goalMaxMonths is the furthest estimate; goalChartMonths ends the projection earlier, to keep the history readable
	goalMaxMonths, goalChartMonths = 720, 240
)

// GoalDay is the progress of a goal on a day
type GoalDay struct {
	Date  time.Time
	Value decimal.Decimal
}

// GoalMonth is the net flow of a month (its first day)
type GoalMonth struct {
	Month time.Time
	Saved decimal.Decimal
}

// GoalTrack is what happened to the accounts of a goal, in the base currency
type GoalTrack struct {
	Value  decimal.Decimal
	Points []GoalDay
	Months []GoalMonth
	// Monthly is the average net flow of the complete months since MonthlyFrom (nil: not enough history)
	Monthly     *decimal.Decimal
	MonthlyFrom time.Time
}

func firstOfMonth(day time.Time, months int) time.Time {
	return time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
}

// monthsBetween returns the number of complete months from a day to another
func monthsBetween(from, to time.Time) int {
	n := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
	if addMonths(from, n).After(to) {
		n--
	}
	return n
}

// GoalFrom returns the first day of the snapshots needed by TrackGoal: the day before the first month
func GoalFrom(start, last time.Time) time.Time {
	from := firstOfMonth(last, -goalHistoryMonths)
	if start.Before(from) {
		from = firstOfMonth(start, 0)
	}
	return from.AddDate(0, 0, -1)
}

// TrackGoal follows the accounts of a goal until the last day: what they are worth, or (saving) their net flows since the
// start. The flow of the very first day is what the accounts already held when they were added, never a saving.
func TrackGoal(snapshots []AccountSnapshot, start, last time.Time, saving bool) GoalTrack {
	from := GoalFrom(start, last)
	values, flows := map[time.Time]decimal.Decimal{}, map[time.Time]decimal.Decimal{}
	first := last.AddDate(0, 0, 1)
	for _, s := range snapshots {
		if s.Date.Before(from) || s.Date.After(last) {
			continue
		}
		if s.Date.Before(first) {
			first = s.Date
		}
		values[s.Date], flows[s.Date] = values[s.Date].Add(s.MarketValue), flows[s.Date].Add(s.NetExternalFlow)
	}
	delete(flows, first)

	var track GoalTrack
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		if day.After(from) {
			if day.Equal(first) || day.Day() == 1 {
				track.Months = append(track.Months, GoalMonth{Month: firstOfMonth(day, 0)})
			}
			month := &track.Months[len(track.Months)-1]
			month.Saved = month.Saved.Add(flows[day])
		}
		followed := true
		if saving {
			if followed = !day.Before(start); followed {
				track.Value = track.Value.Add(flows[day])
			}
		} else {
			track.Value = values[day]
		}
		if followed && (len(track.Points) == 0 || day.Equal(last) || day.AddDate(0, 0, 1).Day() == 1) {
			track.Points = append(track.Points, GoalDay{Date: day, Value: track.Value})
		}
	}

	// the complete months: neither the one of the first snapshot nor the current one
	oldest, end := firstOfMonth(first, 1), firstOfMonth(last.AddDate(0, 0, 1), 0)
	track.MonthlyFrom = later(oldest, firstOfMonth(start.AddDate(0, 0, -1), 1))
	if monthsBetween(track.MonthlyFrom, end) < goalMinMonths {
		track.MonthlyFrom = later(oldest, firstOfMonth(end, -goalHistoryMonths))
	}
	if n := monthsBetween(track.MonthlyFrom, end); n > 0 {
		total := decimal.Zero
		for _, m := range track.Months {
			if !m.Month.Before(track.MonthlyFrom) && m.Month.Before(end) {
				total = total.Add(m.Saved)
			}
		}
		monthly := total.Div(decimal.NewFromInt(int64(n)))
		track.Monthly = &monthly
	}
	return track
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// GoalRequired returns the monthly saving which reaches the target in time, rounded up to the cent (false when the date is
// not to come). The last month can be incomplete: it still gets a saving when it is the only one.
func GoalRequired(value, target decimal.Decimal, last, to time.Time) (decimal.Decimal, bool) {
	if !to.After(last) {
		return decimal.Zero, false
	}
	missing := decimal.Max(decimal.Zero, target.Sub(value))
	return missing.Div(decimal.NewFromInt(int64(max(monthsBetween(last, to), 1)))).RoundCeil(2), true
}

// GoalEstimate returns the day when the monthly saving reaches the target, and the value of each month until then (false
// when it is already reached, never is, or is too far)
func GoalEstimate(value, target, monthly decimal.Decimal, last time.Time) (time.Time, []GoalDay, bool) {
	if !monthly.IsPositive() || !value.LessThan(target) {
		return time.Time{}, nil, false
	}
	months := target.Sub(value).Div(monthly).Ceil()
	if months.GreaterThan(decimal.NewFromInt(goalMaxMonths)) {
		return time.Time{}, nil, false
	}
	n := int(months.IntPart())
	var points []GoalDay
	for i := 1; i <= min(n, goalChartMonths); i++ {
		points = append(points, GoalDay{Date: addMonths(last, i), Value: decimal.Min(target, value.Add(monthly.Mul(decimal.NewFromInt(int64(i)))))})
	}
	return addMonths(last, n), points, true
}
