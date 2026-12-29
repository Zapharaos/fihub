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

// GetGoals implements the GetGoals RPC method: the goals with their progress until the last snapshot (today without any). Without exchange rate the figures of a goal are left empty: it can still be edited and exported.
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
		from := portfolio.GoalFrom(last, last)
		for _, g := range goals {
			if start, _ := models.ParseDay(g.StartDate); portfolio.GoalFrom(start, last).Before(from) {
				from = portfolio.GoalFrom(start, last)
			}
		}
		if snapshots, err = repositories.R().AccountSnapshots(ctx, sc.filter(from, last)); err != nil {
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

// goalFigures fills the progress of a goal; rate converts the base currency into the one of the goal, the past amounts
// included: the history then ends on the value shown.
func goalFigures(detail *portfoliopb.GoalDetail, g models.Goal, snapshots []portfolio.AccountSnapshot, last time.Time, rate decimal.Decimal) {
	counted := make([]portfolio.AccountSnapshot, 0, len(snapshots))
	for _, a := range snapshots {
		if g.AllAccounts || slices.Contains(g.AccountIDs, a.AccountID) {
			counted = append(counted, a)
		}
	}
	start, _ := models.ParseDay(g.StartDate)
	track := portfolio.TrackGoal(counted, start, last, g.Kind == models.GoalKindSaving)
	factor := rate.Mul(g.Share).Div(decimal.NewFromInt(100))
	value := track.Value.Mul(factor)
	detail.Value, detail.Progress = amount(value), percent(value, g.Target)
	for _, p := range track.Points {
		detail.Points = append(detail.Points, &portfoliopb.GoalPoint{Date: dayString(p.Date), Value: amount(p.Value.Mul(factor))})
	}
	for _, m := range track.Months {
		detail.Months = append(detail.Months, &portfoliopb.GoalMonth{Month: dayString(m.Month), Saved: amount(m.Saved.Mul(factor))})
	}

	var required, monthly decimal.Decimal
	var ahead bool
	if g.TargetDate != nil {
		to, _ := models.ParseDay(*g.TargetDate)
		if required, ahead = portfolio.GoalRequired(value, g.Target, last, to); ahead {
			detail.RequiredMonthly = amount(required)
		}
	}
	if track.Monthly != nil {
		monthly = track.Monthly.Mul(factor).Round(2)
		detail.Monthly, detail.MonthlyFrom = amount(monthly), dayString(track.MonthlyFrom)
		if estimated, points, ok := portfolio.GoalEstimate(value, g.Target, monthly, last); ok {
			detail.EstimatedDate = dayString(estimated)
			for _, p := range points {
				detail.Points = append(detail.Points, &portfoliopb.GoalPoint{Date: dayString(p.Date), Value: amount(p.Value), Projected: true})
			}
		}
	}
	switch {
	case !value.LessThan(g.Target):
		detail.Status = models.GoalReached
	case g.TargetDate != nil && !ahead:
		detail.Status = models.GoalOverdue
	case g.TargetDate == nil || track.Monthly == nil:
		detail.Status = models.GoalInProgress
	case monthly.LessThan(required):
		detail.Status = models.GoalBehind
	default:
		detail.Status = models.GoalOnTrack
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
