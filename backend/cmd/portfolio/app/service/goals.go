package service

import (
	"context"
	"errors"
	"slices"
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

// GetGoals implements the GetGoals RPC method: the goals with their progress and their projection, from the last snapshot
// (today without any). Without exchange rate the figures of a goal are left empty: it can still be edited and exported.
func (s *Service) GetGoals(ctx context.Context, req *portfoliopb.GetGoalsRequest) (*portfoliopb.GetGoalsResponse, error) {
	sc, err := s.scope(ctx, req.GetUserId(), nil, false)
	if err != nil {
		return nil, err
	}
	goals, err := repositories.GoalsR().ListGoals(ctx, sc.userID)
	if err != nil {
		return nil, internal(err, "Failed to get the goals")
	}
	response := &portfoliopb.GetGoalsResponse{}
	if len(goals) == 0 {
		return response, nil
	}
	last := portfolio.Day(s.now())
	var snapshots []portfolio.AccountSnapshot
	if !sc.empty() {
		last = *sc.last
		if snapshots, err = repositories.R().AccountSnapshots(ctx, sc.filter(portfolio.SavingFrom(last), last)); err != nil {
			return nil, internal(err, "Failed to get the account snapshots")
		}
	}
	rates := map[string]decimal.Decimal{}
	for _, g := range goals {
		rate, ok := rates[g.Currency]
		if !ok {
			if rate, err = s.goalRate(ctx, sc.base, g.Currency, last); err != nil {
				return nil, err
			}
			rates[g.Currency] = rate
		}
		detail := &portfoliopb.GoalDetail{Goal: mappers.GoalToProto(g)}
		if rate.IsPositive() {
			goalFigures(detail, g, snapshots, last, rate)
		}
		response.Goals = append(response.Goals, detail)
	}
	return response, nil
}

// goalRate returns the rate from the base currency to the one of a goal (0 when unknown)
func (s *Service) goalRate(ctx context.Context, base, currency string, day time.Time) (decimal.Decimal, error) {
	if base == currency {
		return decimal.NewFromInt(1), nil
	}
	service := s.fx()
	if service == nil {
		return decimal.Zero, nil
	}
	rates, err := service.Rates(ctx, base, currency, []time.Time{day})
	if err != nil {
		return decimal.Zero, internal(err, "Failed to get the exchange rates")
	}
	return rates[dayString(day)], nil
}

// goalFigures fills the progress and the projection of a goal; rate converts the base currency into the one of the goal
func goalFigures(detail *portfoliopb.GoalDetail, g models.Goal, snapshots []portfolio.AccountSnapshot, last time.Time, rate decimal.Decimal) {
	counted := make([]portfolio.AccountSnapshot, 0, len(snapshots))
	value := decimal.Zero
	for _, a := range snapshots {
		if !g.AllAccounts && !slices.Contains(g.AccountIDs, a.AccountID) {
			continue
		}
		counted = append(counted, a)
		if a.Date.Equal(last) {
			value = value.Add(a.MarketValue)
		}
	}
	value = value.Mul(rate)
	detail.Value, detail.Progress = amount(value), percent(value, g.Target)

	monthly, known := portfolio.SuggestedSaving(counted, last)
	if monthly = monthly.Mul(rate).Round(2); known {
		detail.SuggestedMonthly = amount(monthly)
	}
	if g.Monthly != nil {
		monthly = *g.Monthly
	}
	to, _ := models.ParseDay(g.TargetDate)
	plan := portfolio.GoalPlan{Value: value, Target: g.Target, Monthly: monthly, From: last, To: to, ReturnRate: g.ReturnRate, Inflation: g.Inflation}
	required, ahead := plan.Required()
	if ahead {
		detail.RequiredMonthly = amount(required)
	}
	switch {
	case !value.LessThan(g.Target):
		detail.Status = models.GoalReached
	case !ahead:
		detail.Status = models.GoalOverdue
	case monthly.LessThan(required):
		detail.Status = models.GoalBehind
	default:
		detail.Status = models.GoalOnTrack
	}
	for _, p := range plan.Project() {
		detail.Points = append(detail.Points, &portfoliopb.GoalPoint{Date: dayString(p.Date), Cautious: amount(p.Cautious), Central: amount(p.Central),
			Optimistic: amount(p.Optimistic)})
	}
}

// SaveGoal implements the SaveGoal RPC method: creates a goal (no id) or replaces it
func (s *Service) SaveGoal(ctx context.Context, req *portfoliopb.SaveGoalRequest) (*portfoliopb.Goal, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	goal, err := mappers.GoalFromProto(req.GetGoal())
	if err != nil {
		return nil, invalid(err)
	}
	if err := goal.Normalize(s.now()); err != nil {
		return nil, invalid(err)
	}
	if !portfolio.IsFiat(goal.Currency) {
		return nil, invalid(models.ErrGoalCurrencyInvalid)
	}
	if goal.ID == uuid.Nil {
		existing, err := repositories.GoalsR().ListGoals(ctx, userID)
		if err != nil {
			return nil, internal(err, "Failed to get the goals")
		}
		if len(existing) >= models.MaxGoals {
			return nil, invalid(models.ErrGoalLimit)
		}
	}
	goal.ID, err = repositories.GoalsR().SaveGoal(ctx, userID, goal)
	if errors.Is(err, models.ErrGoalAccountsInvalid) {
		return nil, invalid(err)
	}
	if err != nil {
		return nil, goalFailed(err, "Failed to save the goal")
	}
	return mappers.GoalToProto(goal), nil
}

// DeleteGoal implements the DeleteGoal RPC method
func (s *Service) DeleteGoal(ctx context.Context, req *portfoliopb.DeleteGoalRequest) (*portfoliopb.DeleteGoalResponse, error) {
	userID, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, invalid(models.ErrGoalInvalid)
	}
	if err := repositories.GoalsR().DeleteGoal(ctx, userID, id); err != nil {
		return nil, goalFailed(err, "Failed to delete the goal")
	}
	return &portfoliopb.DeleteGoalResponse{}, nil
}

// goalFailed converts the error of a write
func goalFailed(err error, message string) error {
	if errors.Is(err, models.ErrGoalNotFound) {
		return status.Error(codes.NotFound, err.Error())
	}
	return internal(err, message)
}
