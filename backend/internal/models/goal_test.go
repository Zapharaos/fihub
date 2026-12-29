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
	account, target := uuid.New(), "2035-01-01"
	valid := func() GoalInput {
		return GoalInput{Name: " House ", Kind: GoalKindValue, Currency: "eur", Target: d("100000.004"), StartDate: "2026-01-01", TargetDate: &target, Share: d("50"),
			AccountIDs: []uuid.UUID{account, account}}
	}
	g := valid()
	require.NoError(t, g.Normalize(now))
	assert.Equal(t, "House", g.Name)
	assert.Equal(t, "EUR", g.Currency)
	assert.Equal(t, "100000", g.Target.String())
	assert.Equal(t, []uuid.UUID{account}, g.AccountIDs)

	g = valid()
	past := "2020-01-01"
	g.AllAccounts, g.StartDate, g.TargetDate = true, "2019-01-01", &past
	require.NoError(t, g.Normalize(now), "an overdue goal can be edited")
	assert.Empty(t, g.AccountIDs)

	far, early := "2086-01-16", "2025-12-31"
	for want, change := range map[error]func(*GoalInput){
		ErrGoalNameInvalid:     func(g *GoalInput) { g.Name = " " },
		ErrGoalAmountInvalid:   func(g *GoalInput) { g.Target = d("0.001") },
		ErrGoalDateInvalid:     func(g *GoalInput) { g.TargetDate = &far },
		ErrGoalShareInvalid:    func(g *GoalInput) { g.Share = d("0.001") },
		ErrGoalInvalid:         func(g *GoalInput) { g.Kind = "other" },
		ErrGoalAccountsInvalid: func(g *GoalInput) { g.AccountIDs = nil },
	} {
		g := valid()
		change(&g)
		assert.ErrorIs(t, g.Normalize(now), want)
	}
	g = valid()
	g.TargetDate = &early
	assert.ErrorIs(t, g.Normalize(now), ErrGoalDateInvalid, "before the start")
	g = valid()
	g.StartDate = "2026-01-17"
	assert.ErrorIs(t, g.Normalize(now), ErrGoalDateInvalid, "not started")
	g = valid()
	g.TargetDate = nil
	assert.NoError(t, g.Normalize(now))
}
