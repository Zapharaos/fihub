package middleware

import (
	"context"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/audit"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/authcookie"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/server"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/internal/app"
	"github.com/Zapharaos/fihub-backend/internal/grpcutil"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http"
	"strings"
)

// extractToken extracts the token from the Authorization header.
// Both "Bearer <token>" and raw "<token>" values are accepted.
// Tokens passed in the query string are intentionally not supported: URLs leak into logs, history and Referer headers.
func extractToken(r *http.Request) string {
	token := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	return token
}

// validationErrorStatus tells a refused token (401) from a check that could not be done (503): clients drop their
// session on a 401.
func validationErrorStatus(err error) int {
	switch status.Code(err) {
	case codes.Internal, codes.Unavailable, codes.DeadlineExceeded:
		return http.StatusServiceUnavailable
	default:
		return http.StatusUnauthorized
	}
}

// AuthMiddleware is a middleware for authenticating requests.
// Personal access tokens are refused on every route: they are meant for the MCP server only.
func AuthMiddleware(config server.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// No auth in insecure mode
			if !config.Security {
				next.ServeHTTP(w, r)
				return
			}

			// Authorization header first (API clients), then HttpOnly cookie (browser clients)
			token := extractToken(r)
			if token == "" {
				token = authcookie.Get(r)
				// Cookie-based auth is exposed to CSRF: state-changing requests must carry a custom header,
				// which cross-origin pages cannot send without passing the CORS preflight.
				if token != "" && !authcookie.IsSafeMethod(r.Method) && !authcookie.HasCSRFHeader(r) {
					w.WriteHeader(http.StatusForbidden)
					return
				}
			}
			if token == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			userID := ""
			sessionID := ""

			// Gateway mode: skip validation
			// WARNING: this is a security risk, don't use unless you know what you're doing.
			if config.GatewayMode {
				// Extract user ID from token
				response, err := clients.C().Auth().ExtractUserIDFromToken(r.Context(), &authpb.ExtractUserIDFromTokenRequest{
					Token: token,
				})
				if err != nil {
					zap.L().Error("ExtractUserID", zap.Error(err))
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				userID = response.GetUserId()
			} else {
				// Validate token
				response, err := clients.C().Auth().ValidateToken(r.Context(), &authpb.ValidateTokenRequest{
					Token: token,
				})
				if err != nil {
					zap.L().Error("ValidateToken", zap.Error(err))
					w.WriteHeader(validationErrorStatus(err))
					return
				}
				if response.GetPersonalAccessToken() {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				userID = response.GetUserId()
				sessionID = response.GetSessionId()
			}

			ctx := context.WithValue(withUserID(r.Context(), userID), app.ContextKeySessionID, sessionID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// withUserID sets the authenticated user in the context, and in its metadata for the gRPC clients
func withUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(grpcutil.AddUserIDToContextMetadata(ctx, userID), app.ContextKeyUserID, userID)
}

// PersonalAccessToken authenticates the requests of the MCP server. Only a personal access token of the Authorization
// header is accepted: neither the cookie of the browser nor the token of a session.
func PersonalAccessToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := http.StatusUnauthorized
		if token := extractToken(r); token != "" {
			response, err := clients.C().Auth().ValidateToken(r.Context(), &authpb.ValidateTokenRequest{
				Token: token, IpAddress: audit.ClientIP(r), UserAgent: r.UserAgent(),
			})
			if err == nil && response.GetPersonalAccessToken() {
				ctx := context.WithValue(withUserID(r.Context(), response.GetUserId()), app.ContextKeyTokenID, response.GetTokenId())
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			if err != nil {
				zap.L().Warn("MCP ValidateToken", zap.Error(err))
				code = validationErrorStatus(err)
			}
		}
		if code == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		w.WriteHeader(code)
	})
}
