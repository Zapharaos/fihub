package models

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoalNormalize(t *testing.T) {
	d := decimal.RequireFromString
	now := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	account := uuid.New()
	valid := func() GoalInput {
		return GoalInput{Name: " House ", Currency: "eur", Target: d("100000.004"), TargetDate: "2035-01-01", ReturnRate: d("4"), Inflation: d("2"),
			AccountIDs: []uuid.UUID{account, account}}
	}
	g := valid()
	require.NoError(t, g.Normalize(now))
	assert.Equal(t, "House", g.Name)
	assert.Equal(t, "EUR", g.Currency)
	assert.Equal(t, "100000", g.Target.String())
	assert.Equal(t, []uuid.UUID{account}, g.AccountIDs)

	g = valid()
	g.AllAccounts, g.TargetDate = true, "2020-01-01"
	require.NoError(t, g.Normalize(now), "an overdue goal can be edited")
	assert.Empty(t, g.AccountIDs)

	negative := d("-1")
	for want, change := range map[error]func(*GoalInput){
		ErrGoalNameInvalid:     func(g *GoalInput) { g.Name = " " },
		ErrGoalAmountInvalid:   func(g *GoalInput) { g.Target = d("0.001") },
		ErrGoalDateInvalid:     func(g *GoalInput) { g.TargetDate = "2086-01-16" },
		ErrGoalRateInvalid:     func(g *GoalInput) { g.ReturnRate = d("30.1") },
		ErrGoalAccountsInvalid: func(g *GoalInput) { g.AccountIDs = nil },
	} {
		g := valid()
		change(&g)
		assert.ErrorIs(t, g.Normalize(now), want)
	}
	g = valid()
	g.Monthly = &negative
	assert.ErrorIs(t, g.Normalize(now), ErrGoalAmountInvalid)
}
