package service

import (
	"context"
	"testing"

	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (f *twoFactorFixture) expectSession() {
	f.repository.EXPECT().IsUserBlocked(gomock.Any()).Return(false, nil)
	f.repository.EXPECT().DeviceKnown(gomock.Any(), gomock.Any()).Return(false, false, nil)
	f.repository.EXPECT().LastSessionCountry(gomock.Any()).Return("", nil)
	f.repository.EXPECT().CreateSession(gomock.Any()).Return(nil)
}

func TestGenerateExternalToken(t *testing.T) {
	ctx := context.Background()
	req := &authpb.GenerateExternalTokenRequest{
		Email: "jane@example.com", Issuer: "https://idp/", Subject: "sub",
		ManagedRoles: []string{"superadmin", "user"}, GrantedRoles: []string{"user"},
	}

	t.Run("identity required", func(t *testing.T) {
		_, err := NewAuthService(nil).GenerateExternalToken(ctx, &authpb.GenerateExternalTokenRequest{Email: "e"})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("linked: opens the account of the identity, nothing is dropped", func(t *testing.T) {
		f := newTwoFactorFixture(t, true)
		f.repository.EXPECT().GetUserIDByIdentity("https://idp/", "sub").Return(f.userID, true, nil)
		f.userClient.EXPECT().GetUser(gomock.Any(), gomock.Any()).Return(&userpb.GetUserResponse{User: &userpb.User{Id: f.userID.String()}}, nil)
		f.expectSession()

		response, err := f.service.GenerateExternalToken(ctx, req)
		require.NoError(t, err)
		assert.NotEmpty(t, response.GetToken())
	})

	t.Run("first link without two-factor drops the local credentials", func(t *testing.T) {
		f := newTwoFactorFixture(t, false)
		f.repository.EXPECT().GetUserIDByIdentity(gomock.Any(), gomock.Any()).Return(uuid.Nil, false, nil)
		f.userClient.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).Return(&userpb.GetByEmailResponse{User: &userpb.User{Id: f.userID.String()}}, nil)
		f.repository.EXPECT().GetTwoFactor(f.userID).Return(f.stored, true, nil) // setup never confirmed
		gomock.InOrder(
			f.userClient.EXPECT().UpdateUserPassword(gomock.Any(), gomock.Any()).Return(&userpb.UpdateUserPasswordResponse{}, nil),
			f.repository.EXPECT().RevokeOtherSessions(f.userID, uuid.Nil).Return(int64(1), nil),
			f.repository.EXPECT().RevokeAllMCPTokens(f.userID).Return(nil),
			f.repository.EXPECT().LinkIdentity(f.userID, "https://idp/", "sub").Return(nil),
		)
		f.expectSession()

		response, err := f.service.GenerateExternalToken(ctx, req)
		require.NoError(t, err)
		assert.NotEmpty(t, response.GetToken())
	})

	t.Run("not linked when the credentials could not be dropped", func(t *testing.T) {
		f := newTwoFactorFixture(t, false)
		f.repository.EXPECT().GetUserIDByIdentity(gomock.Any(), gomock.Any()).Return(uuid.Nil, false, nil)
		f.userClient.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).Return(&userpb.GetByEmailResponse{User: &userpb.User{Id: f.userID.String()}}, nil)
		f.repository.EXPECT().GetTwoFactor(f.userID).Return(f.stored, false, nil)
		f.userClient.EXPECT().UpdateUserPassword(gomock.Any(), gomock.Any()).Return(&userpb.UpdateUserPasswordResponse{}, nil)
		f.repository.EXPECT().RevokeOtherSessions(f.userID, uuid.Nil).Return(int64(0), assert.AnError)

		_, err := f.service.GenerateExternalToken(ctx, req)
		assert.Equal(t, codes.Internal, status.Code(err))
	})

	t.Run("first link with two-factor asks for the code and keeps the credentials", func(t *testing.T) {
		f := newTwoFactorFixture(t, true)
		f.repository.EXPECT().GetUserIDByIdentity(gomock.Any(), gomock.Any()).Return(uuid.Nil, false, nil)
		f.userClient.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).Return(&userpb.GetByEmailResponse{User: &userpb.User{Id: f.userID.String()}}, nil)
		f.repository.EXPECT().GetTwoFactor(f.userID).Return(f.stored, true, nil).AnyTimes()

		response, err := f.service.GenerateExternalToken(ctx, req)
		require.NoError(t, err)
		assert.Empty(t, response.GetToken(), "no session before the code")
		require.NotEmpty(t, response.GetChallengeToken())

		// A wrong code links nothing
		verify := &authpb.VerifyTwoFactorLoginRequest{ChallengeToken: response.GetChallengeToken(), Code: "000000"}
		_, err = f.service.VerifyTwoFactorLogin(ctx, verify)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		f.repository.EXPECT().ConsumeTwoFactorStep(f.userID, gomock.Any()).Return(true, nil)
		f.repository.EXPECT().LinkIdentity(f.userID, "https://idp/", "sub").Return(nil)
		f.expectSession()
		verify.Code = f.code(t)
		login, err := f.service.VerifyTwoFactorLogin(ctx, verify)
		require.NoError(t, err)
		assert.NotEmpty(t, login.GetToken())
		assert.Equal(t, f.userID.String(), login.GetUserId())
		assert.Equal(t, req.GetManagedRoles(), login.GetManagedRoles())
		assert.Equal(t, req.GetGrantedRoles(), login.GetGrantedRoles())
	})
}
