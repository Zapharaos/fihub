package service

import (
	"context"
	"github.com/Zapharaos/fihub-backend/cmd/auth/app/otp"
	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/Zapharaos/fihub-backend/internal/grpcutil"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/notifications"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ResetForgottenPassword resets the forgotten password for a user
func (s *AuthService) ResetForgottenPassword(ctx context.Context, req *authpb.ResetForgottenPasswordRequest) (*authpb.ResetForgottenPasswordResponse, error) {
	purpose := authpb.OtpPurpose_PASSWORD_RESET

	// Validate the request
	err := otp.IsFinalRequestValid(ctx, purpose, req.GetUserId(), req.GetRequestId())
	if err != nil {
		return nil, err
	}

	// Setup metadata for gRPC clients as context
	// We can trust the userID here because it has been validated in the OTP process
	userClientCtx := grpcutil.AddUserIDToContextMetadata(ctx, req.GetUserId())

	// Update the user password
	_, err = s.userClient.UpdateUserPassword(userClientCtx, &userpb.UpdateUserPasswordRequest{
		Id:           req.GetUserId(),
		Password:     req.GetPassword(),
		Confirmation: req.GetConfirmation(),
	})
	if err != nil {
		zap.L().Error("failed to update user password", zap.Error(err))
		return nil, err
	}

	// Delete the key from Redis
	otp.CleanupRedisKey(ctx, otp.BuildOtpRequestKey(req.GetUserId(), purpose))

	// Every session is closed : whoever knew the previous password is logged out
	s.afterPasswordChange(req.GetUserId(), true)

	return &authpb.ResetForgottenPasswordResponse{
		Success: true,
	}, nil
}

// UpdatePassword updates the current user password
func (s *AuthService) UpdatePassword(ctx context.Context, req *authpb.UpdatePasswordRequest) (*authpb.UpdatePasswordResponse, error) {
	purpose := authpb.OtpPurpose_PASSWORD_CHANGE

	ctx = grpcutil.PropagateContextMetadata(ctx)

	// Validate the request
	err := otp.IsFinalRequestValid(ctx, authpb.OtpPurpose_PASSWORD_CHANGE, req.GetUserId(), req.GetRequestId())
	if err != nil {
		return nil, err
	}

	// Update the user password
	_, err = s.userClient.UpdateUserPassword(ctx, &userpb.UpdateUserPasswordRequest{
		Id:           req.GetUserId(),
		Password:     req.GetPassword(),
		Confirmation: req.GetConfirmation(),
	})
	if err != nil {
		zap.L().Error("failed to update user password", zap.Error(err))
		return nil, err
	}

	// Delete the key from Redis
	otp.CleanupRedisKey(ctx, otp.BuildOtpRequestKey(req.GetUserId(), purpose))

	// The API closes the other sessions: only it knows the current one, which stays open
	s.afterPasswordChange(req.GetUserId(), false)

	return &authpb.UpdatePasswordResponse{
		Success: true,
	}, nil
}

// CreateUser creates a new user account
func (s *AuthService) CreateUser(ctx context.Context, req *authpb.CreateUserRequest) (*authpb.CreateUserResponse, error) {
	purpose := authpb.OtpPurpose_USER_SIGNUP

	// Checked again here: signups may have been disabled after the code was sent
	if err := requireSignupEnabled(); err != nil {
		return nil, err
	}

	// Validate the request
	err := otp.IsFinalRequestValid(ctx, purpose, req.GetEmail(), req.GetRequestId())
	if err != nil {
		return nil, err
	}

	// Update the user password
	_, err = s.userClient.CreateUser(ctx, &userpb.CreateUserRequest{
		Email:        req.GetEmail(),
		Password:     req.GetPassword(),
		Confirmation: req.GetConfirmation(),
		Checkbox:     req.GetCheckbox(),
		FirstName:    req.GetFirstName(),
		LastName:     req.GetLastName(),
	})
	if err != nil {
		zap.L().Error("failed to create user", zap.Error(err))
		return nil, err
	}

	// Delete the key from Redis
	otp.CleanupRedisKey(ctx, otp.BuildOtpRequestKey(req.GetEmail(), purpose))

	return &authpb.CreateUserResponse{
		Success: true,
	}, nil
}

// afterPasswordChange revokes the personal access tokens of the user, closes its sessions if asked, and notifies it
func (s *AuthService) afterPasswordChange(userID string, closeSessions bool) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return
	}
	if repository := repositories.R(); repository != nil {
		if err = repository.RevokeAllMCPTokens(id); err != nil {
			zap.L().Error("failed to revoke the tokens", zap.Error(err))
		}
		if closeSessions {
			if _, err = repository.RevokeOtherSessions(id, uuid.Nil); err != nil {
				zap.L().Warn("failed to revoke the sessions", zap.Error(err))
			}
		}
	}
	notifications.Notify(id, models.NotificationPasswordChange, nil)
}
