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

func TestGoalPlan(t *testing.T) {
	d := decimal.RequireFromString
	plan := GoalPlan{Value: d("1000"), Target: d("2200"), Monthly: d("100"), From: goalDay("2026-01-31"), To: goalDay("2027-01-31"),
		ReturnRate: d("2"), Inflation: d("2")}

	// the return only makes up for the inflation: plain additions
	points := plan.Project()
	require.Len(t, points, 13)
	assert.Equal(t, "2026-02-28", points[1].Date.Format(DateLayout))
	assert.Equal(t, "2200", points[12].Central.String())
	assert.True(t, points[12].Cautious.LessThan(points[12].Central) && points[12].Central.LessThan(points[12].Optimistic))
	required, ok := plan.Required()
	assert.True(t, ok)
	assert.Equal(t, "100", required.String())

	// 10 % a year without inflation nor saving
	plan = GoalPlan{Value: d("1000"), Target: d("5000"), From: goalDay("2026-01-01"), To: goalDay("2028-01-01"), ReturnRate: d("10")}
	points = plan.Project()
	assert.Equal(t, "1210", points[24].Central.String())
	assert.Equal(t, "1166.4", points[24].Cautious.String())

	// saving what is required reaches the target
	plan.Monthly, _ = plan.Required()
	points = plan.Project()
	assert.False(t, points[24].Central.LessThan(plan.Target))
	assert.True(t, points[24].Central.LessThan(plan.Target.Add(d("1"))))

	// already reached
	plan.Value = d("6000")
	required, ok = plan.Required()
	assert.True(t, ok)
	assert.True(t, required.IsZero())

	// less than a month: one saving, on the target date
	plan.To = goalDay("2026-01-11")
	points = plan.Project()
	require.Len(t, points, 2)
	assert.Equal(t, plan.To, points[1].Date)

	// not to come
	plan.To = plan.From
	assert.Empty(t, plan.Project())
	_, ok = plan.Required()
	assert.False(t, ok)
}

func TestSuggestedSaving(t *testing.T) {
	d := decimal.RequireFromString
	// one snapshot a day, a flow on some days
	snapshots := func(from, to string, flows map[string]string) (out []AccountSnapshot) {
		for day := goalDay(from); !day.After(goalDay(to)); day = day.AddDate(0, 0, 1) {
			s := AccountSnapshot{Date: day}
			if flow, ok := flows[day.Format(DateLayout)]; ok {
				s.NetExternalFlow = d(flow)
			}
			out = append(out, s)
		}
		return out
	}
	flows := map[string]string{"2025-11-10": "50000", "2025-12-05": "300", "2026-01-05": "500", "2026-02-05": "9000"}

	saving, ok := SuggestedSaving(snapshots("2025-11-10", "2026-02-15", flows), goalDay("2026-02-15"))
	assert.True(t, ok)
	assert.Equal(t, "400", saving.String(), "neither the first month nor the current one")

	saving, _ = SuggestedSaving(snapshots("2025-11-10", "2026-01-31", flows), goalDay("2026-01-31"))
	assert.Equal(t, "400", saving.String(), "the last month is complete")

	_, ok = SuggestedSaving(snapshots("2026-01-05", "2026-02-15", flows), goalDay("2026-02-15"))
	assert.False(t, ok, "no complete month")
	_, ok = SuggestedSaving(nil, goalDay("2026-02-15"))
	assert.False(t, ok)

	saving, ok = SuggestedSaving(snapshots("2025-11-10", "2026-01-31", map[string]string{"2025-12-05": "-300"}), goalDay("2026-01-31"))
	assert.True(t, ok)
	assert.True(t, saving.IsZero(), "withdrawals: no negative saving")

	// a long history: twelve months, the first of them included
	last := goalDay("2026-02-15")
	assert.Equal(t, "2025-01-31", SavingFrom(last).Format(DateLayout))
	saving, _ = SuggestedSaving(snapshots("2025-01-31", "2026-02-15", map[string]string{"2025-01-31": "7000", "2025-02-01": "1200"}), last)
	assert.Equal(t, "100", saving.String())
}
