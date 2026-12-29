package service

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/fx"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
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

// goal is worth what the accounts are, from the first transaction to 2025-01-10
func goal(target string, accounts ...string) *portfoliopb.Goal {
	to := "2025-01-10"
	return &portfoliopb.Goal{Name: "House", Kind: "value", Currency: "EUR", Target: target, StartDate: "2024-01-01", TargetDate: &to, Share: "100",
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

	// on 2024-01-10: 5 shares at 120 in the CTO, 1 BTC at 25000 in the wallet, bought for 20000 on the 3rd
	past, half, noDate, saved := goal("50000"), goal("13400"), goal("50000"), goal("50000", wallet.String(), cto.String())
	day := "2024-01-10"
	past.TargetDate, half.Share, noDate.TargetDate, saved.Kind = &day, "50", nil, "saving"
	goals := get(goal("26800"), goal("25600"), goal("1200", cto.String()), past, goal("1000", uuid.NewString()), half, noDate, saved)
	var values, statuses []string
	for _, g := range goals {
		values, statuses = append(values, g.GetValue()), append(statuses, g.GetStatus())
	}
	assert.Equal(t, []string{"25600", "25600", "600", "25600", "0", "12800", "25600"}, values[:7])
	assert.Equal(t, []string{"in_progress", "reached", "in_progress", "overdue", "in_progress", "in_progress", "in_progress", "in_progress"}, statuses)
	assert.Equal(t, "100", goals[0].GetRequiredMonthly())
	assert.Equal(t, "50", goals[2].GetProgress())
	assert.Equal(t, "50", goals[5].GetRequiredMonthly())
	assert.Empty(t, goals[3].GetRequiredMonthly())
	assert.Empty(t, goals[6].GetRequiredMonthly())
	assert.Empty(t, goals[0].GetMonthly(), "no complete month")
	assert.Equal(t, "2024-01-10", goals[0].GetPoints()[1].GetDate())
	// the first buy is the opening balance; the sale and the dividend leave the accounts, which do not track their cash
	assert.Equal(t, "19395", goals[7].GetValue())
	assert.Equal(t, "19395", goals[7].GetMonths()[0].GetSaved())

	// another currency
	dollars := goal("1000", cto.String())
	dollars.Currency = "usd"
	detail := get(dollars)[0]
	assert.Equal(t, "House", detail.GetGoal().GetName(), "still editable without rate")
	assert.Empty(t, detail.GetValue())
	assert.Empty(t, detail.GetStatus())
	rates["2024-01-10"] = dec("1.5")
	assert.Equal(t, "900", get(dollars)[0].GetValue())
}

func TestGoalFigures(t *testing.T) {
	var snapshots []portfolio.AccountSnapshot
	last := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	for d := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC); !d.After(last); d = d.AddDate(0, 0, 1) {
		s := portfolio.AccountSnapshot{Date: d, MarketValue: dec("1000")}
		if d.Day() == 5 {
			s.NetExternalFlow = dec("200")
		}
		snapshots = append(snapshots, s)
	}
	figures := func(target string) *portfoliopb.GoalDetail {
		to, detail := "2025-06-15", &portfoliopb.GoalDetail{}
		goalFigures(detail, models.Goal{GoalInput: models.GoalInput{Kind: models.GoalKindValue, Target: dec(target), StartDate: "2024-06-01", TargetDate: &to,
			Share: dec("50"), AllAccounts: true}}, snapshots, last, dec("1"))
		return detail
	}
	onTrack, behind := figures("1700"), figures("1700.01")
	assert.Equal(t, []string{"on_track", "100", "100", "2024-02-01", "2025-06-15"},
		[]string{onTrack.GetStatus(), onTrack.GetMonthly(), onTrack.GetRequiredMonthly(), onTrack.GetMonthlyFrom(), onTrack.GetEstimatedDate()})
	assert.Equal(t, []string{"behind", "2025-07-15"}, []string{behind.GetStatus(), behind.GetEstimatedDate()})
	points := onTrack.GetPoints()
	assert.Equal(t, "1700", points[len(points)-1].GetValue())
	assert.True(t, points[len(points)-1].GetProjected())
	assert.False(t, points[len(points)-13].GetProjected())
	assert.Equal(t, "500", points[len(points)-13].GetValue())
}

func TestGoalsWithoutAccounts(t *testing.T) {
	t.Cleanup(repositories.ReplaceGlobals(repositories.NewMemory()))
	t.Cleanup(repositories.ReplaceGoalsGlobals(&fakeGoals{}))
	svc := &Service{Now: func() time.Time { return day(10).Add(15 * time.Hour) }}
	_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String(), Goal: goal("1200")})
	require.NoError(t, err)
	r, err := svc.GetGoals(ctx(), &portfoliopb.GetGoalsRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.Equal(t, "in_progress", r.GetGoals()[0].GetStatus())
	assert.Equal(t, "100", r.GetGoals()[0].GetRequiredMonthly())
}

func TestSaveGoalErrors(t *testing.T) {
	repo := &fakeGoals{}
	t.Cleanup(repositories.ReplaceGoalsGlobals(repo))
	svc := &Service{Now: func() time.Time { return day(10) }}
	save := func(change func(g *portfoliopb.Goal)) error {
		g := goal("1000")
		change(g)
		_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String(), Goal: g})
		return err
	}
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Currency = "BTC" }), codes.InvalidArgument, "goal-currency-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Target = "" }), codes.InvalidArgument, "goal-amount-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Share = "101" }), codes.InvalidArgument, "goal-share-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.AllAccounts = false }), codes.InvalidArgument, "goal-accounts-invalid")
	assertCode(t, save(func(g *portfoliopb.Goal) { g.Id = uuid.NewString() }), codes.NotFound, "goal-not-found")
	_, err := svc.SaveGoal(ctx(), &portfoliopb.SaveGoalRequest{UserId: user.String()})
	assertCode(t, err, codes.InvalidArgument, "goal-amount-invalid")
	repo.goals = make([]models.Goal, models.MaxGoals)
	assertCode(t, save(func(*portfoliopb.Goal) {}), codes.InvalidArgument, "goal-limit-exceeded")
}
