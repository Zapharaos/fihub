package mappers

import (
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// GoalToProto converts a goal
func GoalToProto(g models.Goal) *portfoliopb.Goal {
	out := &portfoliopb.Goal{Id: idToProto(g.ID), Name: g.Name, Currency: g.Currency, Target: boundedAmount(g.Target), TargetDate: g.TargetDate,
		Monthly: optionalAmount(g.Monthly), ReturnRate: boundedAmount(g.ReturnRate), Inflation: boundedAmount(g.Inflation), AllAccounts: g.AllAccounts}
	for _, id := range g.AccountIDs {
		out.AccountIds = append(out.AccountIds, id.String())
	}
	return out
}

// GoalFromProto converts a goal (ErrGoalAmountInvalid when an amount cannot be read)
func GoalFromProto(g *portfoliopb.Goal) (models.Goal, error) {
	var amounts amountParser
	out := models.Goal{ID: parseUUIDOrNil(g.GetId()), GoalInput: models.GoalInput{
		Name: g.GetName(), Currency: g.GetCurrency(), Target: amounts.parse(g.GetTarget()), TargetDate: g.GetTargetDate(),
		ReturnRate: amounts.parse(g.GetReturnRate()), Inflation: amounts.parse(g.GetInflation()), AllAccounts: g.GetAllAccounts(), AccountIDs: []uuid.UUID{},
	}}
	if g != nil {
		out.Monthly = amounts.parseOptional(g.Monthly)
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
			SuggestedMonthly: d.GetSuggestedMonthly(), RequiredMonthly: d.GetRequiredMonthly(), Points: []models.GoalPoint{}}
		for _, p := range d.GetPoints() {
			detail.Points = append(detail.Points, models.GoalPoint{Date: p.GetDate(), Cautious: p.GetCautious(), Central: p.GetCentral(), Optimistic: p.GetOptimistic()})
		}
		out.Goals = append(out.Goals, detail)
	}
	return out
}
