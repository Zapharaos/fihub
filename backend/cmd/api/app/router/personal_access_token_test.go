package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/server"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestPersonalAccessTokenRefusedEverywhere calls every registered route but the public ones and the MCP server, so that
// a new route is covered without being listed here.
func TestPersonalAccessTokenRefusedEverywhere(t *testing.T) {
	viper.Set("API_BASE_PATH", "/api/v1")
	auth := mocks.NewMockAuthServiceClient(gomock.NewController(t))
	auth.EXPECT().ValidateToken(gomock.Any(), gomock.Any()).
		Return(&authpb.ValidateTokenResponse{UserId: uuid.NewString(), PersonalAccessToken: true}, nil).AnyTimes()
	clients.ReplaceGlobals(clients.NewClients(clients.WithAuthClient(auth)))
	router := New(server.Config{Security: true})

	public := []string{"/healthz", "/readyz", "/metrics", "/api/v1/health", "/api/v1/bank/callback", "/api/v1/auth/", "/api/v1/mcp"}
	checked := map[string]bool{}
	require.NoError(t, chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		for _, prefix := range public {
			if strings.HasPrefix(route, prefix) {
				return nil
			}
		}
		req := httptest.NewRequest(method, strings.NewReplacer("{", "", "}", "").Replace(route), nil)
		req.Header.Set("Authorization", "Bearer fihub_mcp_x")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s", method, route)
		checked[method+" "+strings.TrimSuffix(route, "/")] = true
		return nil
	}))

	for _, route := range []string{
		"DELETE /api/v1/user/me", "POST /api/v1/user/me/2fa/setup", "POST /api/v1/user/me/email/request",
		"POST /api/v1/user/me/mcp/tokens", "PUT /api/v1/admin/settings/oidc", "GET /api/v1/transaction",
	} {
		assert.True(t, checked[route], "%s was not checked", route)
	}
}
