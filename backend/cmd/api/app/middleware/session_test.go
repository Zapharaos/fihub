package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/server"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/internal/app"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestAuthMiddleware_SessionAndPersonalAccessToken tests the session ID in the context and the refusal of the personal access tokens
func TestAuthMiddleware_SessionAndPersonalAccessToken(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		response   *authpb.ValidateTokenResponse
		expectCode int
		expectSess string
	}{
		{"session id is exposed", "/api/v1/transaction", &authpb.ValidateTokenResponse{UserId: "u", SessionId: "s1"}, http.StatusOK, "s1"},
		{"token without session", "/api/v1/transaction", &authpb.ValidateTokenResponse{UserId: "u"}, http.StatusOK, ""},
		{"personal access token is refused", "/api/v1/transaction", &authpb.ValidateTokenResponse{UserId: "u", PersonalAccessToken: true}, http.StatusForbidden, ""},
		{"a session token manages its sessions", "/api/v1/user/me/sessions", &authpb.ValidateTokenResponse{UserId: "u", SessionId: "s1"}, http.StatusOK, "s1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			authClient := mocks.NewMockAuthServiceClient(ctrl)
			authClient.EXPECT().ValidateToken(gomock.Any(), gomock.Any()).Return(tt.response, nil)
			clients.ReplaceGlobals(clients.NewClients(clients.WithAuthClient(authClient)))

			var session any
			handler := AuthMiddleware(server.Config{Security: true})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				session = r.Context().Value(app.ContextKeySessionID)
			}))
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Header.Set("Authorization", "Bearer some-token")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectCode, rec.Code)
			if tt.expectCode == http.StatusOK {
				assert.Equal(t, tt.expectSess, session)
			}
		})
	}
}

// TestAuthMiddleware_ValidationErrors tests that an outage is not answered like a refused token
func TestAuthMiddleware_ValidationErrors(t *testing.T) {
	for code, want := range map[codes.Code]int{
		codes.Unauthenticated:  http.StatusUnauthorized,
		codes.InvalidArgument:  http.StatusUnauthorized,
		codes.Internal:         http.StatusServiceUnavailable,
		codes.Unavailable:      http.StatusServiceUnavailable,
		codes.DeadlineExceeded: http.StatusServiceUnavailable,
	} {
		t.Run(code.String(), func(t *testing.T) {
			authClient := mocks.NewMockAuthServiceClient(gomock.NewController(t))
			authClient.EXPECT().ValidateToken(gomock.Any(), gomock.Any()).Return(nil, status.Error(code, "boom"))
			clients.ReplaceGlobals(clients.NewClients(clients.WithAuthClient(authClient)))

			req := httptest.NewRequest(http.MethodGet, "/api/v1/transaction", nil)
			req.Header.Set("Authorization", "Bearer some-token")
			rec := httptest.NewRecorder()
			AuthMiddleware(server.Config{Security: true})(http.NotFoundHandler()).ServeHTTP(rec, req)
			assert.Equal(t, want, rec.Code)
		})
	}
}
