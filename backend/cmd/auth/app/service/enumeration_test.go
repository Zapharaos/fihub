package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Asking for a code gives the same answers whether the email has an account or not
func TestGenerateOTP_DoesNotTellWhichAccountsExist(t *testing.T) {
	ctx := context.Background()
	viper.Set("OTP_LENGTH", 6)
	t.Cleanup(func() { viper.Set("OTP_LENGTH", nil) })

	for _, purpose := range []authpb.OtpPurpose{authpb.OtpPurpose_PASSWORD_RESET, authpb.OtpPurpose_USER_SIGNUP} {
		t.Run(purpose.String(), func(t *testing.T) {
			f := newTwoFactorFixture(t, false)
			f.repository.EXPECT().GetSetting(signupSettingKey).Return("", false, nil).AnyTimes()
			f.repository.EXPECT().GetTwoFactor(gomock.Any()).Return(models.TwoFactor{}, false, nil).AnyTimes()
			f.userClient.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, req *userpb.GetByEmailRequest, _ ...any) (*userpb.GetByEmailResponse, error) {
					if req.GetEmail() == "known@test.ut" {
						return &userpb.GetByEmailResponse{User: &userpb.User{Id: f.userID.String(), Email: req.GetEmail()}}, nil
					}
					return nil, status.Error(codes.NotFound, "not found")
				}).AnyTimes()

			ask := func(email string) (first, second *authpb.GenerateOTPResponse) {
				req := &authpb.GenerateOTPRequest{Identifier: email, Purpose: purpose, Language: "en"}
				first, err := f.service.GenerateOTP(ctx, req)
				require.NoError(t, err)
				second, err = f.service.GenerateOTP(ctx, req)
				require.NoError(t, err)
				return first, second
			}
			known, knownAgain := ask("known@test.ut")
			unknown, unknownAgain := ask("unknown@test.ut")

			for _, pair := range [][2]*authpb.GenerateOTPResponse{{known, unknown}, {knownAgain, unknownAgain}} {
				assert.Equal(t, pair[0].GetMethod(), pair[1].GetMethod())
				assert.Equal(t, pair[0].GetError(), pair[1].GetError())
				assert.InDelta(t, pair[0].GetExpiresAt().AsTime().Unix(), pair[1].GetExpiresAt().AsTime().Unix(), 2)
			}
			assert.Equal(t, unknown.GetIdentifier(), unknownAgain.GetIdentifier())
			if purpose == authpb.OtpPurpose_PASSWORD_RESET {
				id, err := uuid.Parse(unknown.GetIdentifier())
				require.NoError(t, err)
				assert.Equal(t, f.userID.Version(), id.Version())
				assert.Equal(t, f.userID.Variant(), id.Variant())
			}

			// Same error for a wrong code
			for _, identifier := range []string{known.GetIdentifier(), unknown.GetIdentifier()} {
				_, err := f.service.ValidateOTP(ctx, &authpb.ValidateOTPRequest{Identifier: identifier, Purpose: purpose, Otp: "x"})
				assert.Equal(t, codes.InvalidArgument, status.Code(err))
			}
		})
	}
}

// An unreadable two-factor status must not fall back to the weaker email code
func TestUsesAuthenticator_FailsClosed(t *testing.T) {
	f := newTwoFactorFixture(t, true)
	f.repository.EXPECT().GetTwoFactor(f.userID).Return(models.TwoFactor{}, false, errors.New("down")).Times(2)
	f.userClient.EXPECT().GetUser(gomock.Any(), gomock.Any()).Return(&userpb.GetUserResponse{User: &userpb.User{Id: f.userID.String(), Email: "e"}}, nil)

	_, err := f.service.GenerateOTP(context.Background(), &authpb.GenerateOTPRequest{
		Identifier: f.userID.String(), Purpose: authpb.OtpPurpose_PASSWORD_CHANGE, Language: "en"})
	assert.Equal(t, codes.Internal, status.Code(err))
	storeOtp(t, f.userID.String(), authpb.OtpPurpose_PASSWORD_CHANGE, "123456")
	_, err = f.service.ValidateOTP(context.Background(), &authpb.ValidateOTPRequest{
		Identifier: f.userID.String(), Purpose: authpb.OtpPurpose_PASSWORD_CHANGE, Otp: "123456"})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestGenerateToken_AccountLimit(t *testing.T) {
	f := newTwoFactorFixture(t, false)
	ctx := context.Background()
	f.repository.EXPECT().GetTwoFactor(f.userID).Return(models.TwoFactor{}, false, errors.New("stop here")).AnyTimes()
	f.userClient.EXPECT().AuthenticateUser(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, req *userpb.AuthenticateUserRequest, _ ...any) (*userpb.AuthenticateUserResponse, error) {
			if req.GetPassword() == "right" {
				return &userpb.AuthenticateUserResponse{User: &userpb.User{Id: f.userID.String()}}, nil
			}
			return nil, status.Error(codes.InvalidArgument, "invalid")
		}).AnyTimes()
	login := func(email, password string) codes.Code {
		_, err := f.service.GenerateToken(ctx, &authpb.GenerateTokenRequest{Email: email, Password: password})
		return status.Code(err)
	}

	// The right password starts the count over
	for range loginAccountAttempts - 1 {
		assert.Equal(t, codes.InvalidArgument, login("a@test.ut", "wrong"))
	}
	assert.Equal(t, codes.Internal, login("a@test.ut", "right"), "password accepted, stopped by the two-factor check")

	for range loginAccountAttempts {
		assert.Equal(t, codes.InvalidArgument, login("a@test.ut", "wrong"))
	}
	assert.Equal(t, codes.ResourceExhausted, login(" A@test.ut", "right"), "the right password is refused too")
	assert.Equal(t, codes.InvalidArgument, login("b@test.ut", "wrong"), "the other accounts are not affected")

	f.redis.FastForward(loginAccountWindow)
	assert.Equal(t, codes.InvalidArgument, login("a@test.ut", "wrong"), "the lock ends with the window")
}
