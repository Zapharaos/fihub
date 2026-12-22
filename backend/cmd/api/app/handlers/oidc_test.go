package handlers_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/securitypb"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// fakeIDP is an OpenID Connect provider answering the claims of the current test. Its issuer ends with a slash.
type fakeIDP struct {
	*httptest.Server
	key          *rsa.PrivateKey
	claims       jwt.MapClaims
	userInfo     map[string]any
	userInfoDown bool
}

func newFakeIDP(t *testing.T) *fakeIDP {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	idp := &fakeIDP{key: key}
	reply := func(w http.ResponseWriter, body any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"issuer": idp.URL + "/", "authorization_endpoint": idp.URL + "/auth", "token_endpoint": idp.URL + "/token",
			"userinfo_endpoint": idp.URL + "/userinfo", "jwks_uri": idp.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"keys": []any{map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		if idp.userInfoDown {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		reply(w, idp.userInfo)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, idp.claims).SignedString(key)
		assert.NoError(t, err)
		reply(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": signed})
	})
	idp.Server = httptest.NewServer(mux)
	t.Cleanup(idp.Close)
	return idp
}

// login runs the login redirect then the callback, and returns where the browser ends up
func (idp *fakeIDP) login(t *testing.T, claims map[string]any) (*url.URL, *http.Response) {
	rec := httptest.NewRecorder()
	handlers.OIDCLogin(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
	require.Equal(t, http.StatusFound, rec.Code)
	start, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)

	idp.claims = jwt.MapClaims{"iss": idp.URL + "/", "aud": "fihub", "sub": "s1", "exp": time.Now().Add(time.Minute).Unix(),
		"nonce": start.Query().Get("nonce"), "email": "jane@example.com", "email_verified": true}
	maps.Copy(idp.claims, claims)

	req := httptest.NewRequest(http.MethodGet, "/callback?code=c&state="+url.QueryEscape(start.Query().Get("state")), nil)
	for _, cookie := range rec.Result().Cookies() {
		req.AddCookie(cookie)
	}
	rec = httptest.NewRecorder()
	handlers.OIDCCallback(rec, req)
	require.Equal(t, http.StatusFound, rec.Code)
	target, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	return target, rec.Result()
}

func TestOIDCCallback(t *testing.T) {
	viper.Set("OIDC_UI_REDIRECT_URL", "https://fihub.example/dashboard")
	t.Cleanup(func() { viper.Set("OIDC_UI_REDIRECT_URL", "") })
	idp := newFakeIDP(t)
	idp.userInfo = map[string]any{"sub": "s1", "groups": []string{"admins"}}

	ctrl := gomock.NewController(t)
	auth, security := mocks.NewMockAuthServiceClient(ctrl), mocks.NewMockSecurityServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithAuthClient(auth), clients.WithSecurityClient(security)))
	auth.EXPECT().GetOIDCSettings(gomock.Any(), gomock.Any()).Return(&authpb.OIDCSettings{
		Enabled: true, IssuerUrl: idp.URL + "/", ClientId: "fihub", RedirectUrl: "https://fihub.example/callback", AdminRoles: []string{"admins"},
	}, nil).AnyTimes()

	expectRoles := func(granted []string) {
		security.EXPECT().SyncUserRoles(gomock.Any(), &securitypb.SyncUserRolesRequest{
			UserId: "u", ManagedRoles: []string{"superadmin"}, GrantedRoles: granted,
		}).Return(&securitypb.SyncUserRolesResponse{}, nil)
	}
	expectToken := func(response *authpb.GenerateExternalTokenResponse, granted []string) {
		auth.EXPECT().GenerateExternalToken(gomock.Any(), &authpb.GenerateExternalTokenRequest{
			Email: "jane@example.com", IpAddress: "192.0.2.1", Issuer: idp.URL + "/", Subject: "s1",
			ManagedRoles: []string{"superadmin"}, GrantedRoles: granted,
		}).Return(response, nil)
	}
	opened := &authpb.GenerateExternalTokenResponse{Token: "jwt", UserId: "u"}
	admin := []string{"superadmin"}

	// Roles from the userinfo answer
	expectToken(opened, admin)
	expectRoles(admin)
	target, response := idp.login(t, nil)
	assert.Equal(t, "/dashboard", target.Path)
	assert.Len(t, response.Cookies(), 2, "state cookie cleared, session cookie set")

	// Two-factor account: the code is asked first, no session nor roles yet
	expectToken(&authpb.GenerateExternalTokenResponse{UserId: "u", ChallengeToken: "chal"}, admin)
	target, response = idp.login(t, nil)
	assert.Equal(t, "https://fihub.example/auth#sso_challenge=chal", target.String())
	assert.Len(t, response.Cookies(), 1)

	// Userinfo down: the roles are unknown, not empty. The login fails and changes nothing (no call expected)
	idp.userInfoDown = true
	target, _ = idp.login(t, nil)
	assert.Equal(t, "provider-unavailable", target.Query().Get("sso_error"))

	// Userinfo down but roles in the ID token
	expectToken(opened, admin)
	expectRoles(admin)
	target, _ = idp.login(t, map[string]any{"groups": []string{"admins"}})
	assert.Equal(t, "/dashboard", target.Path)

	// The provider answers without the role: removed
	idp.userInfoDown = false
	idp.userInfo = map[string]any{"sub": "s1"}
	expectToken(opened, nil)
	expectRoles(nil)
	target, _ = idp.login(t, nil)
	assert.Equal(t, "/dashboard", target.Path)
}

func TestVerifyTwoFactorLogin_SyncsTheSSORoles(t *testing.T) {
	ctrl := gomock.NewController(t)
	auth, security := mocks.NewMockAuthServiceClient(ctrl), mocks.NewMockSecurityServiceClient(ctrl)
	clients.ReplaceGlobals(clients.NewClients(clients.WithAuthClient(auth), clients.WithSecurityClient(security)))
	auth.EXPECT().VerifyTwoFactorLogin(gomock.Any(), gomock.Any()).Return(&authpb.GenerateTokenResponse{
		Token: "jwt", UserId: "u", ManagedRoles: []string{"superadmin"},
	}, nil).Times(2)
	verify := func() *httptest.ResponseRecorder {
		return serveAs(t, http.MethodPost, "/2fa", "/2fa", handlers.VerifyTwoFactorLogin, []byte(`{"challenge_token":"c","code":"123456"}`), "application/json", "", "")
	}

	security.EXPECT().SyncUserRoles(gomock.Any(), &securitypb.SyncUserRolesRequest{UserId: "u", ManagedRoles: []string{"superadmin"}}).
		Return(&securitypb.SyncUserRolesResponse{}, nil)
	assert.NotEmpty(t, verify().Result().Cookies())

	security.EXPECT().SyncUserRoles(gomock.Any(), gomock.Any()).Return(nil, assert.AnError)
	assert.Empty(t, verify().Result().Cookies(), "no session with roles out of date")
}
