package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers/render"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// GetGoals godoc
//
// @Id 				GetGoals
//
// @Summary 		List the goals
// @Description 	Returns the goals with their progress, the monthly saving needed and a projection until the target date in three
// @Description 	scenarios: the expected return, 2 points less and 2 points more. The figures are in the currency of the goal and in the
// @Description 	money of today. Properties and loans are left out.
// @Tags 			Portfolio
// @Produce 		json
// @Security 		Bearer
// @Success 		200 {object} 	models.Goals 				"goals"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/goals [get]
func GetGoals(w http.ResponseWriter, r *http.Request) {
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	response, err := clients.C().Portfolio().GetGoals(r.Context(), &portfoliopb.GetGoalsRequest{UserId: userID})
	if err != nil {
		portfolioError(w, r, err, "Get goals")
		return
	}
	render.JSON(w, r, mappers.GoalsFromProto(response))
}

// CreateGoal godoc
//
// @Id 				CreateGoal
//
// @Summary 		Create a goal
// @Description 	Without a monthly saving, the projection uses the average of the recent net flows.
// @Tags 			Portfolio
// @Accept 			json
// @Produce 		json
// @Param 			goal 	body 	models.GoalInput 	true 	"goal (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Goal 				"goal"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (body-invalid, goal-name-invalid, goal-currency-invalid, goal-amount-invalid, goal-date-invalid, goal-rate-invalid, goal-accounts-invalid, goal-limit-exceeded)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/goals [post]
func CreateGoal(w http.ResponseWriter, r *http.Request) {
	saveGoal(w, r, uuid.Nil)
}

// UpdateGoal godoc
//
// @Id 				UpdateGoal
//
// @Summary 		Update a goal
// @Description 	Without a monthly saving, the projection uses the average of the recent net flows.
// @Tags 			Portfolio
// @Accept 			json
// @Produce 		json
// @Param 			id 		path 	string 				true 	"goal ID"
// @Param 			goal 	body 	models.GoalInput 	true 	"goal (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Goal 				"goal"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (body-invalid, goal-name-invalid, goal-currency-invalid, goal-amount-invalid, goal-date-invalid, goal-rate-invalid, goal-accounts-invalid)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/goals/{id} [put]
func UpdateGoal(w http.ResponseWriter, r *http.Request) {
	id, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	saveGoal(w, r, id)
}

func saveGoal(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	goal := models.Goal{ID: id}
	if err := json.NewDecoder(r.Body).Decode(&goal.GoalInput); err != nil {
		render.BadRequest(w, r, errBodyInvalid)
		return
	}
	response, err := clients.C().Portfolio().SaveGoal(r.Context(), &portfoliopb.SaveGoalRequest{UserId: userID, Goal: mappers.GoalToProto(goal)})
	if err != nil {
		portfolioError(w, r, err, "Save goal")
		return
	}
	if goal, err = mappers.GoalFromProto(response); err != nil {
		portfolioError(w, r, err, "Save goal")
		return
	}
	render.JSON(w, r, goal)
}

// DeleteGoal godoc
//
// @Id 				DeleteGoal
//
// @Summary 		Delete a goal
// @Tags 			Portfolio
// @Produce 		json
// @Param 			id 			path 	string 		true 	"goal ID"
// @Security 		Bearer
// @Success 		200 {string} 	string 						"Status OK"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/goals/{id} [delete]
func DeleteGoal(w http.ResponseWriter, r *http.Request) {
	id, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	if _, err := clients.C().Portfolio().DeleteGoal(r.Context(), &portfoliopb.DeleteGoalRequest{UserId: userID, Id: id.String()}); err != nil {
		portfolioError(w, r, err, "Delete goal")
		return
	}
	render.OK(w, r)
}
