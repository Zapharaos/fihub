package handlers_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGoalHandlersRequireAuthentication(t *testing.T) {
	setPortfolioClient(t, "", false, uuid.New(), "")
	for _, h := range []http.HandlerFunc{handlers.GetGoals, handlers.CreateGoal, handlers.UpdateGoal, handlers.DeleteGoal} {
		assert.Equal(t, http.StatusUnauthorized, serve(h, "POST", "/portfolio/goals", strings.NewReader("{}"), "application/json").StatusCode)
	}
}

func TestGoalHandlers(t *testing.T) {
	user, id := uuid.NewString(), uuid.New()
	pc := setPortfolioClient(t, user, true, id, "")
	body := `{"id":"` + uuid.NewString() + `","name":"House","kind":"saving","currency":"EUR","target":"1000","start_date":"2026-01-01","target_date":null,"share":"50","all_accounts":true}`

	pc.EXPECT().SaveGoal(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *portfoliopb.SaveGoalRequest, _ ...any) (*portfoliopb.Goal, error) {
		assert.Equal(t, user, req.GetUserId())
		assert.Equal(t, id.String(), req.GetGoal().GetId(), "the id of the path, not the one of the body")
		assert.Nil(t, req.GetGoal().TargetDate)
		return req.GetGoal(), nil
	})
	resp := serve(handlers.UpdateGoal, "PUT", "/portfolio/goals/x", strings.NewReader(body), "application/json")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	goal := decodeJSON(t, resp)
	assert.Equal(t, "1000", goal["target"])
	assert.Equal(t, "saving", goal["kind"])
	assert.Equal(t, "50", goal["share"])
	assert.Equal(t, []any{}, goal["account_ids"])

	pc.EXPECT().SaveGoal(gomock.Any(), gomock.Any()).Return(nil, status.Error(codes.InvalidArgument, "goal-name-invalid"))
	assert.Equal(t, http.StatusBadRequest, serve(handlers.CreateGoal, "POST", "/portfolio/goals", strings.NewReader("{}"), "application/json").StatusCode)
	assert.Equal(t, http.StatusBadRequest, serve(handlers.CreateGoal, "POST", "/portfolio/goals", strings.NewReader("{"), "application/json").StatusCode)

	pc.EXPECT().DeleteGoal(gomock.Any(), gomock.Any()).Return(nil, status.Error(codes.NotFound, "goal-not-found"))
	assert.Equal(t, http.StatusNotFound, serve(handlers.DeleteGoal, "DELETE", "/portfolio/goals/x", nil, "").StatusCode)

	pc.EXPECT().GetGoals(gomock.Any(), gomock.Any()).Return(&portfoliopb.GetGoalsResponse{}, nil)
	assert.Equal(t, []any{}, decodeJSON(t, serve(handlers.GetGoals, "GET", "/portfolio/goals", nil, ""))["goals"])
}
