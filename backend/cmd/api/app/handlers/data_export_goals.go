package handlers

import (
	"context"
	"strings"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// importGoals adds the goals of a bundle; accountIDs maps its accounts to the ones of this instance. The goals the user
// already has (same name and target date) are kept. An account which was not imported keeps its id: the service refuses
// it unless it is one of the user, so that a goal never silently counts less than it did.
func importGoals(ctx context.Context, userID string, goals []models.Goal, accountIDs map[uuid.UUID]uuid.UUID, result *ProfileImportResult) error {
	client := clients.C().Portfolio()
	response, err := client.GetGoals(ctx, &portfoliopb.GetGoalsRequest{UserId: userID})
	if err != nil {
		return err
	}
	key := func(g models.Goal) string {
		return strings.ToLower(strings.TrimSpace(g.Name)) + "/" + strings.TrimSpace(g.TargetDate)
	}
	existing := map[string]bool{}
	for _, g := range mappers.GoalsFromProto(response).Goals {
		existing[key(g.Goal)] = true
	}
	for _, g := range goals {
		if existing[key(g)] {
			result.GoalsExisting++
			continue
		}
		g.ID = uuid.Nil
		for i, id := range g.AccountIDs {
			if imported, ok := accountIDs[id]; ok {
				g.AccountIDs[i] = imported
			}
		}
		if _, err := client.SaveGoal(ctx, &portfoliopb.SaveGoalRequest{UserId: userID, Goal: mappers.GoalToProto(g)}); err != nil {
			result.Errors = append(result.Errors, "goal "+g.Name+": "+err.Error())
			continue
		}
		result.GoalsCreated++
	}
	return nil
}
