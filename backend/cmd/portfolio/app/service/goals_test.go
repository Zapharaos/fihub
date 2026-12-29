package service

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/fx"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
)

// fakeGoals is a GoalsRepository of a single user
type fakeGoals struct {
	repositories.GoalsRepository
	goals []models.Goal
}

func (f *fakeGoals) ListGoals(context.Context, uuid.UUID) ([]models.Goal, error) { return f.goals, nil }
func (f *fakeGoals) SaveGoal(_ context.Context, _ uuid.UUID, g models.Goal) (uuid.UUID, error) {
	if g.ID != uuid.Nil {
		return uuid.Nil, models.ErrGoalNotFound
	}
	g.ID = uuid.New()
	f.goals = append(f.goals, g)
	return g.ID, nil
}

func saving(target, monthly string, accounts ...string) *portfoliopb.Goal {
	return &portfoliopb.Goal{Name: "House", Currency: "EUR", Target: target, TargetDate: "2025-01-10", Monthly: &monthly, ReturnRate: "2", Inflation: "2",
		AllAccounts: len(accounts) == 0, AccountIds: accounts}
}

func TestGoals(t *testing.T) {
	_, svc, _ := setup(t)
	repo := &fakeGoals{}
	t.Cleanup(repositories.ReplaceGoalsGlobals(repo))
	rates := fakeRates{}
	svc.FX = func() fx.Service { return rates }
	get := func(goals ...*portfoliopb.Goal) []*portfoliopb.GoalDetail {
		repo.goals = nil
		for _, g := range goals {
			_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String(), Goal: g})
			require.NoError(t, err)
		}
		r, err := svc.GetGoals(ctx(), &portfoliopb.GetGoalsRequest{UserId: user.String()})
		require.NoError(t, err)
		return r.GetGoals()
	}
	assert.Empty(t, get())

	// on 2024-01-10: 5 shares at 120 in the CTO, 1 BTC at 25000 in the wallet
	past := saving("50000", "0")
	past.TargetDate = "2024-01-10"
	noAccount := saving("1000", "0", uuid.NewString())
	suggested := saving("50000", "0")
	suggested.Monthly = nil
	goals := get(saving("26800", "100"), saving("26800.01", "100"), saving("25600", "0"), saving("1200", "50", cto.String()), past, noAccount, suggested)
	var values, statuses []string
	for _, g := range goals {
		values, statuses = append(values, g.GetValue()), append(statuses, g.GetStatus())
	}
	assert.Equal(t, []string{"25600", "25600", "25600", "600", "25600", "0", "25600"}, values)
	assert.Equal(t, []string{"on_track", "behind", "reached", "on_track", "overdue", "behind", "behind"}, statuses)
	assert.Equal(t, "100", goals[0].GetRequiredMonthly())
	assert.Equal(t, "50", goals[3].GetProgress())
	require.Len(t, goals[0].GetPoints(), 13)
	assert.Equal(t, "26800", goals[0].GetPoints()[12].GetCentral())
	assert.Empty(t, goals[4].GetPoints())
	assert.Empty(t, goals[4].GetRequiredMonthly())
	assert.Empty(t, goals[6].GetSuggestedMonthly(), "no complete month")

	// another currency
	dollars := saving("1000", "50", cto.String())
	dollars.Currency = "usd"
	detail := get(dollars)[0]
	assert.Equal(t, "House", detail.GetGoal().GetName(), "still editable without rate")
	assert.Empty(t, detail.GetValue())
	assert.Empty(t, detail.GetStatus())
	rates["2024-01-10"] = dec("1.5")
	assert.Equal(t, "900", get(dollars)[0].GetValue())
}

func TestGoalsWithoutAccounts(t *testing.T) {
	t.Cleanup(repositories.ReplaceGlobals(repositories.NewMemory()))
	t.Cleanup(repositories.ReplaceGoalsGlobals(&fakeGoals{}))
	svc := &Service{Now: func() time.Time { return day(10).Add(15 * time.Hour) }}
	_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String(), Goal: saving("1200", "100")})
	require.NoError(t, err)
	r, err := svc.GetGoals(ctx(), &portfoliopb.GetGoalsRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.Equal(t, "on_track", r.GetGoals()[0].GetStatus())
	assert.Equal(t, "2024-01-10", r.GetGoals()[0].GetPoints()[0].GetDate())
}

func TestSaveGoalErrors(t *testing.T) {
	repo := &fakeGoals{}
	t.Cleanup(repositories.ReplaceGoalsGlobals(repo))
	svc := &Service{Now: func() time.Time { return day(10) }}
	save := func(change func(g *portfoliopb.Goal)) error {
		g := saving("1000", "50")
		change(g)
		_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String(), Goal: g})
		return err
	}
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Currency = "BTC" }), codes.InvalidArgument, "goal-currency-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Target = "" }), codes.InvalidArgument, "goal-amount-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.AllAccounts = false }), codes.InvalidArgument, "goal-accounts-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Id = uuid.NewString() }), codes.NotFound, "goal-not-found")
	_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String()})
	assertCode(t, err, codes.InvalidArgument, "goal-amount-invalid")
	repo.goals = make([]models.Goal, models.MaxGoals)
	assertCode(t, save(func(*portfoliopb.Goal) {}), codes.InvalidArgument, "goal-limit-exceeded")
}
