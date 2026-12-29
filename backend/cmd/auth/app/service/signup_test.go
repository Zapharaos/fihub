package service

import (
	"context"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/securitypb"
	"github.com/Zapharaos/fihub-backend/internal/security"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestSignupSettings(t *testing.T) {
	ctrl := gomock.NewController(t)
	repository := mocks.NewAuthRepository(ctrl)
	t.Cleanup(repositories.ReplaceGlobals(repository))
	s := NewAuthService(nil)

	// Caller with the admin.settings.update permission
	checker := mocks.NewMockPublicSecurityServiceClient(ctrl)
	checker.EXPECT().CheckPermission(gomock.Any(), gomock.Any()).Return(&securitypb.CheckPermissionResponse{HasPermission: true}, nil).AnyTimes()
	security.ReplaceGlobals(security.NewPublicSecurityFacadeWithGrpcClient(checker))

	// Default: enabled
	repository.EXPECT().GetSetting(signupSettingKey).Return("", false, nil)
	got, err := s.GetSignupSettings(context.Background(), nil)
	assert.NoError(t, err)
	assert.True(t, got.GetEnabled())

	// Disabled by the admin
	repository.EXPECT().SetSetting(signupSettingKey, "false").Return(nil)
	repository.EXPECT().GetSetting(signupSettingKey).Return("false", true, nil).Times(2)
	got, err = s.SetSignupEnabled(context.Background(), &authpb.SetSignupEnabledRequest{Enabled: false})
	assert.NoError(t, err)
	assert.False(t, got.GetEnabled())
	assert.Equal(t, ErrSignupDisabled, requireSignupEnabled())

	// Locked by the configuration: the database is not read, the admin cannot enable
	viper.Set("SIGNUP_ENABLED", false)
	t.Cleanup(func() { viper.Set("SIGNUP_ENABLED", true) })
	got, err = s.GetSignupSettings(context.Background(), nil)
	assert.NoError(t, err)
	assert.True(t, got.GetLocked())
	assert.False(t, got.GetEnabled())
	_, err = s.SetSignupEnabled(context.Background(), &authpb.SetSignupEnabledRequest{Enabled: true})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestGenerateExternalToken_UnknownUserWithSignupsDisabled(t *testing.T) {
	ctrl := gomock.NewController(t)
	repository := mocks.NewAuthRepository(ctrl)
	repository.EXPECT().GetSetting(oidcSettingKey).Return("", false, nil)
	repository.EXPECT().GetSetting(signupSettingKey).Return("false", true, nil)
	repository.EXPECT().GetUserIDByIdentity("iss", "sub").Return(uuid.Nil, false, nil)
	t.Cleanup(repositories.ReplaceGlobals(repository))

	userClient := mocks.NewMockUserServiceClient(ctrl)
	userClient.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).Return(nil, status.Error(codes.NotFound, "User not found"))
	// No CreateUser call expected

	_, err := NewAuthService(userClient).GenerateExternalToken(context.Background(),
		&authpb.GenerateExternalTokenRequest{Email: "new@test.com", Issuer: "iss", Subject: "sub"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// Single sign-on has its own setting: unset, it follows the signups; the configuration lock wins over both
func TestRequireExternalSignupEnabled(t *testing.T) {
	yes, no := true, false
	for name, tc := range map[string]struct {
		signups string
		sso     *bool
		locked  bool
		allowed bool
	}{
		"unset, signups open":   {signups: "true", allowed: true},
		"unset, signups closed": {signups: "false"},
		"on, signups closed":    {signups: "false", sso: &yes, allowed: true},
		"off, signups open":     {signups: "true", sso: &no},
		"on, locked":            {signups: "true", sso: &yes, locked: true},
	} {
		t.Run(name, func(t *testing.T) {
			store := memorySettings(t)
			store[signupSettingKey] = tc.signups
			saved, err := NewAuthService(nil).SetOIDCSettings(context.Background(), &authpb.OIDCSettings{SignupEnabled: tc.sso})
			assert.NoError(t, err)
			assert.Equal(t, tc.sso, saved.SignupEnabled)
			viper.Set("SIGNUP_ENABLED", !tc.locked)
			t.Cleanup(func() { viper.Set("SIGNUP_ENABLED", true) })

			if tc.allowed {
				assert.NoError(t, requireExternalSignupEnabled())
			} else {
				assert.Equal(t, ErrSignupDisabled, requireExternalSignupEnabled())
			}
		})
	}
}

func TestGenerateExternalToken_EmailRequired(t *testing.T) {
	_, err := NewAuthService(nil).GenerateExternalToken(context.Background(), &authpb.GenerateExternalTokenRequest{Email: " "})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestSetSignupEnabled_PermissionDenied(t *testing.T) {
	ctrl := gomock.NewController(t)
	repository := mocks.NewAuthRepository(ctrl) // no SetSetting expected
	t.Cleanup(repositories.ReplaceGlobals(repository))
	checker := mocks.NewMockPublicSecurityServiceClient(ctrl)
	checker.EXPECT().CheckPermission(gomock.Any(), gomock.Any()).Return(&securitypb.CheckPermissionResponse{HasPermission: false}, nil)
	security.ReplaceGlobals(security.NewPublicSecurityFacadeWithGrpcClient(checker))

	_, err := NewAuthService(nil).SetSignupEnabled(context.Background(), &authpb.SetSignupEnabledRequest{Enabled: false})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}
