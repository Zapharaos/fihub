package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestClaimRoles(t *testing.T) {
	claims := map[string]any{
		"groups":       []any{"fihub_users", "lldap_admin"},
		"realm_access": map[string]any{"roles": []any{"admin"}},
		"a.b":          "x, y",
		"empty":        []any{},
		"mixed":        []any{"admin", 3},
		"object":       map[string]any{"admin": true},
	}
	for path, want := range map[string][]string{
		"": {"fihub_users", "lldap_admin"}, "realm_access.roles": {"admin"}, `a\.b`: {"x", "y"},
		"missing": nil, "missing.path": nil, "empty": {},
	} {
		roles, err := claimRoles(claims, path)
		assert.NoError(t, err, path)
		assert.Equal(t, want, roles, path)
	}
	// Not the same as "no roles": the login is refused instead of removing the roles
	for _, path := range []string{"mixed", "object", "groups.nested"} {
		_, err := claimRoles(claims, path)
		assert.Error(t, err, path)
	}
}

// "verified" never applies to another email than the one it came with
func TestMergeClaims_EmailVerified(t *testing.T) {
	merge := func(claims, extra map[string]any) (any, any) {
		mergeClaims(claims, extra)
		return claims["email"], claims["email_verified"]
	}
	email, verified := merge(map[string]any{"email": "victim@x.io"}, map[string]any{"email": "me@x.io", "email_verified": true})
	assert.Equal(t, "victim@x.io", email)
	assert.Nil(t, verified)
	_, verified = merge(map[string]any{"email": "victim@x.io"}, map[string]any{"email_verified": true})
	assert.Nil(t, verified)
	email, verified = merge(map[string]any{"email_verified": true}, map[string]any{"email": "victim@x.io", "groups": "a"})
	assert.Equal(t, "victim@x.io", email)
	assert.Nil(t, verified)
	_, verified = merge(map[string]any{"email": "me@x.io"}, map[string]any{"email": "Me@x.io", "email_verified": true})
	assert.Equal(t, true, verified)
}

func TestMapRoles(t *testing.T) {
	settings := &authpb.OIDCSettings{
		AdminRoles:  []string{"lldap_admin"},
		RoleMapping: []string{"fihub_users:user", "broken"},
	}

	managed, granted := mapRoles([]string{"fihub_users"}, settings)
	assert.Equal(t, []string{"superadmin", "user"}, managed)
	assert.Equal(t, []string{"user"}, granted)

	_, granted = mapRoles([]string{"lldap_admin", "fihub_users"}, settings)
	assert.Equal(t, []string{"superadmin", "user"}, granted)

	// No admin roles: superadmin is not managed (kept as assigned by hand)
	managed, _ = mapRoles(nil, &authpb.OIDCSettings{})
	assert.Empty(t, managed)

	assert.True(t, hasAny([]string{"a", "b"}, []string{"c", "b"}))
	assert.False(t, hasAny([]string{"a"}, nil))
}

func TestOIDCUIRedirect(t *testing.T) {
	viper.Set("OIDC_UI_REDIRECT_URL", "https://fihub.example/dashboard")
	t.Cleanup(func() { viper.Set("OIDC_UI_REDIRECT_URL", "") })
	r := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback", nil)
	assert.Equal(t, "https://fihub.example/dashboard", oidcUIRedirect(r, ""))
	assert.Equal(t, "https://fihub.example/auth?sso_error=signup-disabled", oidcUIRedirect(r, "signup-disabled"))
}

func TestOIDCMultipleURLs(t *testing.T) {
	callbacks := "http://localhost:8080/api/v1/auth/oidc/callback, https://fihub.local.example/api/v1/auth/oidc/callback"
	assert.Equal(t, "https://fihub.local.example/api/v1/auth/oidc/callback", pickURL(callbacks, "fihub.local.example"))
	assert.Equal(t, "http://localhost:8080/api/v1/auth/oidc/callback", pickURL(callbacks, "unknown.example"))
	assert.Equal(t, "", pickURL("", "x"))

	viper.Set("CORS_ALLOWED_ORIGIN", "http://localhost:4200,https://fihub.local.example")
	t.Cleanup(func() { viper.Set("CORS_ALLOWED_ORIGIN", "") })
	r := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback", nil)
	r.Host = "internal:8080"
	r.Header.Set("X-Forwarded-Host", "fihub.local.example")
	// no UI configured: the CORS origin of the same host
	assert.Equal(t, "https://fihub.local.example/dashboard", oidcUIRedirect(r, ""))

	r.Header.Del("X-Forwarded-Host")
	r.Host = "localhost:8080"
	assert.Equal(t, "http://localhost:4200/dashboard", oidcUIRedirect(r, ""))

	viper.Set("OIDC_UI_REDIRECT_URL", "http://localhost:4200/dashboard,https://other.example/dashboard")
	t.Cleanup(func() { viper.Set("OIDC_UI_REDIRECT_URL", "") })
	r.Host = "other.example"
	assert.Equal(t, "https://other.example/dashboard", oidcUIRedirect(r, ""))
}
