package mappers

import (
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// GoalToProto converts a goal
func GoalToProto(g models.Goal) *portfoliopb.Goal {
	out := &portfoliopb.Goal{Id: idToProto(g.ID), Name: g.Name, Kind: g.Kind, Currency: g.Currency, Target: boundedAmount(g.Target),
		StartDate: g.StartDate, TargetDate: g.TargetDate, Share: boundedAmount(g.Share), AllAccounts: g.AllAccounts}
	for _, id := range g.AccountIDs {
		out.AccountIds = append(out.AccountIds, id.String())
	}
	return out
}

// GoalFromProto converts a goal (ErrGoalAmountInvalid when an amount cannot be read)
func GoalFromProto(g *portfoliopb.Goal) (models.Goal, error) {
	var amounts amountParser
	out := models.Goal{ID: parseUUIDOrNil(g.GetId()), GoalInput: models.GoalInput{
		Name: g.GetName(), Kind: g.GetKind(), Currency: g.GetCurrency(), Target: amounts.parse(g.GetTarget()), StartDate: g.GetStartDate(),
		Share: amounts.parse(g.GetShare()), AllAccounts: g.GetAllAccounts(), AccountIDs: []uuid.UUID{},
	}}
	if g != nil {
		out.TargetDate = g.TargetDate
	}
	for _, id := range g.GetAccountIds() {
		out.AccountIDs = append(out.AccountIDs, parseUUIDOrNil(id))
	}
	if amounts.err != nil {
		return out, models.ErrGoalAmountInvalid
	}
	return out, nil
}

// GoalsFromProto converts the goals of a user
func GoalsFromProto(r *portfoliopb.GetGoalsResponse) models.Goals {
	out := models.Goals{Goals: []models.GoalDetail{}}
	for _, d := range r.GetGoals() {
		goal, _ := GoalFromProto(d.GetGoal())
		detail := models.GoalDetail{Goal: goal, Status: d.GetStatus(), Value: d.GetValue(), Progress: d.GetProgress(),
			Monthly: d.GetMonthly(), MonthlyFrom: d.GetMonthlyFrom(), RequiredMonthly: d.GetRequiredMonthly(), EstimatedDate: d.GetEstimatedDate(),
			Points: []models.GoalPoint{}, Months: []models.GoalMonth{}}
		for _, p := range d.GetPoints() {
			detail.Points = append(detail.Points, models.GoalPoint{Date: p.GetDate(), Value: p.GetValue(), Projected: p.GetProjected()})
		}
		for _, m := range d.GetMonths() {
			detail.Months = append(detail.Months, models.GoalMonth{Month: m.GetMonth(), Saved: m.GetSaved()})
		}
		out.Goals = append(out.Goals, detail)
	}
	return out
}
