package service

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/securitypb"
	"github.com/Zapharaos/fihub-backend/internal/crypto"
	"github.com/Zapharaos/fihub-backend/internal/security"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// memorySettings is an in-memory app_settings for the OIDC settings tests
func memorySettings(t *testing.T) map[string]string {
	ctrl := gomock.NewController(t)
	store := map[string]string{}
	repository := mocks.NewAuthRepository(ctrl)
	repository.EXPECT().GetSetting(gomock.Any()).DoAndReturn(func(key string) (string, bool, error) {
		v, ok := store[key]
		return v, ok, nil
	}).AnyTimes()
	repository.EXPECT().SetSetting(gomock.Any(), gomock.Any()).DoAndReturn(func(key, value string) error {
		store[key] = value
		return nil
	}).AnyTimes()
	t.Cleanup(repositories.ReplaceGlobals(repository))

	checker := mocks.NewMockPublicSecurityServiceClient(ctrl)
	checker.EXPECT().CheckPermission(gomock.Any(), gomock.Any()).Return(&securitypb.CheckPermissionResponse{HasPermission: true}, nil).AnyTimes()
	security.ReplaceGlobals(security.NewPublicSecurityFacadeWithGrpcClient(checker))

	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	keyring, err := crypto.NewKeyring(1, map[int][]byte{1: key})
	require.NoError(t, err)
	t.Cleanup(crypto.ReplaceGlobals(keyring))
	return store
}

func TestOIDCSettings_EnvDefaults(t *testing.T) {
	memorySettings(t)
	viper.Set("OIDC_ISSUER_URL", "https://auth.example")
	viper.Set("OIDC_CLIENT_ID", "fihub")
	viper.Set("OIDC_CLIENT_SECRET", "env-secret")
	t.Cleanup(func() {
		viper.Set("OIDC_ISSUER_URL", "")
		viper.Set("OIDC_CLIENT_ID", "")
		viper.Set("OIDC_CLIENT_SECRET", "")
	})

	got, err := NewAuthService(nil).GetOIDCSettings(context.Background(), nil)
	require.NoError(t, err)
	assert.True(t, got.GetEnabled())
	assert.Equal(t, "env-secret", got.GetClientSecret())
	assert.Equal(t, []string{"groups"}, got.GetAdditionalScopes())
}

func TestOIDCSettings_SaveEncryptsAndKeepsSecret(t *testing.T) {
	store := memorySettings(t)
	s := NewAuthService(nil)
	ctx := context.Background()

	saved, err := s.SetOIDCSettings(ctx, &authpb.OIDCSettings{
		Enabled: true, IssuerUrl: " https://auth.example/ ", ClientId: "fihub", ClientSecret: "s3cret",
		RedirectUrl: "http://localhost:8080/api/v1/auth/oidc/callback", AdminRoles: []string{" lldap_admin ", ""},
	})
	require.NoError(t, err)
	assert.Empty(t, saved.GetClientSecret(), "never returned to the admin panel")
	assert.True(t, saved.GetClientSecretSet())
	assert.Equal(t, "https://auth.example/", saved.GetIssuerUrl(), "the trailing slash is part of the issuer")
	assert.Equal(t, []string{"lldap_admin"}, saved.GetAdminRoles())
	assert.False(t, strings.Contains(store[oidcSettingKey], "s3cret"), "secret stored encrypted")

	// Saved again without a secret: the stored one is kept
	_, err = s.SetOIDCSettings(ctx, &authpb.OIDCSettings{Enabled: true, IssuerUrl: "https://auth.example/", ClientId: "fihub",
		RedirectUrl: "http://localhost:8080/api/v1/auth/oidc/callback", ProviderName: "Tinyauth"})
	require.NoError(t, err)
	internal, err := s.GetOIDCSettings(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", internal.GetClientSecret())
	assert.Equal(t, "Tinyauth", internal.GetProviderName())
}

// The token exchange sends the secret to the issuer: a changed issuer must not receive the stored one
func TestOIDCSettings_NewIssuerNeedsItsSecret(t *testing.T) {
	memorySettings(t)
	s := NewAuthService(nil)
	ctx := context.Background()
	save := func(issuer, secret string) error {
		_, err := s.SetOIDCSettings(ctx, &authpb.OIDCSettings{IssuerUrl: issuer, ClientSecret: secret})
		return err
	}
	require.NoError(t, save("https://auth.example", ""), "no stored secret to protect")
	require.NoError(t, save("https://auth.example", "s3cret"))

	err := save("https://other.example", "")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, "oidc-client-secret-required", status.Convert(err).Message())
	stored, err := s.GetOIDCSettings(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, "https://auth.example", stored.GetIssuerUrl(), "nothing saved")

	require.NoError(t, save("https://other.example", "new"))
	stored, err = s.GetOIDCSettings(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, "new", stored.GetClientSecret())
}

func TestOIDCSettings_Validation(t *testing.T) {
	memorySettings(t)
	s := NewAuthService(nil)
	_, err := s.SetOIDCSettings(context.Background(), &authpb.OIDCSettings{Enabled: true})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = s.SetOIDCSettings(context.Background(), &authpb.OIDCSettings{RoleMapping: []string{"no-colon"}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = s.SetOIDCSettings(context.Background(), &authpb.OIDCSettings{IconUrl: "javascript:alert(1)"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = s.SetOIDCSettings(context.Background(), &authpb.OIDCSettings{IconUrl: "https://auth.example/logo.svg"})
	assert.NoError(t, err)
}

// Whoever sets the provider and the role mapping can become superadmin: admin.settings.update is not enough
func TestOIDCSettings_SuperadminOnly(t *testing.T) {
	memorySettings(t)
	checker := mocks.NewMockPublicSecurityServiceClient(gomock.NewController(t))
	checker.EXPECT().CheckPermission(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, req *securitypb.CheckPermissionRequest, _ ...grpc.CallOption) (*securitypb.CheckPermissionResponse, error) {
			return &securitypb.CheckPermissionResponse{HasPermission: req.GetPermission() == "admin.settings.update"}, nil
		})
	security.ReplaceGlobals(security.NewPublicSecurityFacadeWithGrpcClient(checker))
	_, err := NewAuthService(nil).SetOIDCSettings(context.Background(), &authpb.OIDCSettings{AdminRoles: []string{"mine"}})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// The public auth configuration reads these settings on every request: writing to viper there kills the process
func TestConfigDefaults_ConcurrentReads(t *testing.T) {
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 200 {
				settings := oidcSettingsFromEnv()
				assert.Equal(t, []string{"groups"}, settings.GetAdditionalScopes())
				assert.False(t, settings.GetSkipEmailVerified())
				assert.False(t, signupLockedByConfig())
			}
		})
	}
	wg.Wait()
}
