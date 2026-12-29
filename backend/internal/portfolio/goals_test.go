package portfolio

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func goalDay(value string) time.Time {
	day, err := time.Parse(DateLayout, value)
	if err != nil {
		panic(err)
	}
	return day
}

func TestTrackGoal(t *testing.T) {
	d := decimal.RequireFromString
	// one snapshot a day worth 100 more than the flows so far
	snapshots := func(from, to string, flows map[string]string) (out []AccountSnapshot) {
		value := d("100")
		for day := goalDay(from); !day.After(goalDay(to)); day = day.AddDate(0, 0, 1) {
			s := AccountSnapshot{Date: day}
			if flow, ok := flows[day.Format(DateLayout)]; ok {
				s.NetExternalFlow = d(flow)
				value = value.Add(s.NetExternalFlow)
			}
			s.MarketValue = value
			out = append(out, s)
		}
		return out
	}
	flows := map[string]string{"2025-11-10": "50000", "2025-11-20": "70", "2025-12-05": "300", "2026-01-05": "500", "2026-02-05": "-100"}
	history := snapshots("2025-11-10", "2026-02-15", flows)
	last := goalDay("2026-02-15")

	// started today: the history before it gives the average, without the first month nor the current one
	track := TrackGoal(history, last, last, false)
	assert.Equal(t, "50870", track.Value.String())
	assert.Equal(t, "400", track.Monthly.String())
	assert.Equal(t, goalDay("2025-12-01"), track.MonthlyFrom)
	var days, saved []string
	for _, p := range track.Points {
		days = append(days, p.Date.Format(DateLayout))
	}
	for _, m := range track.Months {
		saved = append(saved, m.Saved.String())
	}
	assert.Equal(t, []string{"2025-11-10", "2025-11-30", "2025-12-31", "2026-01-31", "2026-02-15"}, days)
	assert.Equal(t, []string{"70", "300", "500", "-100"}, saved, "the opening balance is not a saving")

	// the net deposits since the start
	track = TrackGoal(history, goalDay("2026-01-05"), last, true)
	assert.Equal(t, "400", track.Value.String())
	require.Len(t, track.Points, 3)
	assert.Equal(t, "500", track.Points[0].Value.String())
	assert.Equal(t, "770", TrackGoal(history, goalDay("2020-01-01"), last, true).Value.String(), "started before the first snapshot")
	assert.Empty(t, TrackGoal(history, goalDay("2026-02-16"), last, true).Points, "starts tomorrow")

	// three complete months since the start: only them
	long := map[string]string{"2025-06-05": "9000", "2025-11-05": "100", "2025-12-05": "300", "2026-01-05": "500"}
	track = TrackGoal(snapshots("2024-01-01", "2026-01-31", long), goalDay("2025-11-01"), goalDay("2026-01-31"), false)
	assert.Equal(t, "300", track.Monthly.String(), "the last month is complete")
	assert.Equal(t, goalDay("2025-11-01"), track.MonthlyFrom)
	assert.Equal(t, goalDay("2025-01-01"), track.Months[0].Month)
	track = TrackGoal(snapshots("2024-01-01", "2026-01-31", long), goalDay("2025-11-02"), goalDay("2026-01-31"), false)
	assert.Equal(t, "825", track.Monthly.String(), "two complete months: the last twelve")

	assert.Nil(t, TrackGoal(snapshots("2026-01-05", "2026-02-15", flows), last, last, false).Monthly, "no complete month")
	empty := TrackGoal(nil, goalDay("2025-01-01"), last, false)
	assert.Nil(t, empty.Monthly)
	assert.True(t, empty.Value.IsZero())
	assert.Empty(t, empty.Points)
}

func TestGoalRequiredAndEstimate(t *testing.T) {
	d := decimal.RequireFromString
	last := goalDay("2026-12-29")
	required, ok := GoalRequired(d("25600"), d("60000"), last, goalDay("2031-06-01"))
	assert.True(t, ok)
	assert.Equal(t, "649.06", required.String())
	required, _ = GoalRequired(d("0"), d("100"), last, goalDay("2027-01-02"))
	assert.Equal(t, "100", required.String(), "less than a month")
	_, ok = GoalRequired(d("0"), d("100"), last, last)
	assert.False(t, ok)

	estimated, points, ok := GoalEstimate(d("25600"), d("60000"), d("400"), last)
	assert.True(t, ok)
	assert.Equal(t, goalDay("2034-02-28"), estimated)
	require.Len(t, points, 86)
	assert.Equal(t, "60000", points[85].Value.String())
	for _, c := range [][3]string{{"100", "100", "10"}, {"0", "100", "0"}, {"0", "100", "-5"}, {"0", "100000", "1"}} {
		_, _, ok = GoalEstimate(d(c[0]), d(c[1]), d(c[2]), last)
		assert.False(t, ok, "%v", c)
	}
}
