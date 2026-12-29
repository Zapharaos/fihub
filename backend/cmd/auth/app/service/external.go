package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/Zapharaos/fihub-backend/internal/database"
	"github.com/Zapharaos/fihub-backend/internal/grpcutil"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/notifications"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GenerateExternalToken opens a session for an identity verified by an external provider (SSO).
// The API verified the provider's ID token: this RPC trusts the email, so it must never be exposed directly.
// Unknown emails create an account when the settings allow it (requireExternalSignupEnabled). The second factor is left to the provider, except for
// the first login on an existing account: with two-factor authentication, its code is asked before linking the
// identity (challenge token); without, the local credentials are dropped, someone else may hold them.
func (s *AuthService) GenerateExternalToken(ctx context.Context, req *authpb.GenerateExternalTokenRequest) (*authpb.GenerateExternalTokenResponse, error) {
	email := strings.TrimSpace(req.GetEmail())
	if email == "" {
		return nil, status.Error(codes.InvalidArgument, "email-required")
	}

	if req.GetIssuer() == "" || req.GetSubject() == "" {
		return nil, status.Error(codes.InvalidArgument, "identity-required")
	}

	userID, linked, err := repositories.R().GetUserIDByIdentity(req.GetIssuer(), req.GetSubject())
	if err != nil {
		zap.L().Error("GetUserIDByIdentity", zap.Error(err))
		return nil, status.Error(codes.Internal, "identity-unavailable")
	}

	var user models.User
	if linked {
		found, err := s.userClient.GetUser(grpcutil.AddUserIDToContextMetadata(ctx, userID.String()), &userpb.GetUserRequest{Id: userID.String()})
		if err != nil {
			return nil, err
		}
		user = mappers.UserFromProto(found.GetUser())
	} else {
		found, err := s.userClient.GetByEmail(ctx, &userpb.GetByEmailRequest{Email: email})
		existing := status.Code(err) != codes.NotFound
		if !existing {
			found, err = s.createExternalUser(ctx, req, email)
		}
		if err != nil {
			return nil, err
		}
		user = mappers.UserFromProto(found.GetUser())

		// Refused before touching the account: no credential dropped, no identity linked
		if user.Blocked {
			return nil, status.Error(codes.PermissionDenied, models.ErrAccountBlocked.Error())
		}

		if existing {
			enabled, err := IsTwoFactorEnabled(user.ID)
			if err != nil {
				return nil, err
			}
			if enabled {
				challenge, err := startExternalChallenge(ctx, user, req)
				if err != nil {
					return nil, err
				}
				return &authpb.GenerateExternalTokenResponse{UserId: user.ID.String(), ChallengeToken: challenge}, nil
			}
			if err = s.dropCredentials(ctx, user.ID); err != nil {
				return nil, err
			}
		}
		if err = linkIdentity(user.ID, req); err != nil {
			return nil, err
		}
	}

	token, err := s.startSession(ctx, user, req.GetUserAgent(), req.GetIpAddress())
	if err != nil {
		zap.L().Error("failed to create token", zap.Error(err))
		return nil, err
	}
	return &authpb.GenerateExternalTokenResponse{Token: token, UserId: user.ID.String()}, nil
}

// externalChallengeField holds, in a two-factor challenge, the single sign-on login waiting for the code
const externalChallengeField = "external"

func startExternalChallenge(ctx context.Context, user models.User, req *authpb.GenerateExternalTokenRequest) (string, error) {
	pending, err := json.Marshal(req)
	if err != nil {
		return "", status.Error(codes.Internal, "failed to create the challenge")
	}
	token, err := startTwoFactorChallenge(ctx, user.ID, user.Email)
	if err != nil {
		return "", err
	}
	if err = database.DB().Redis().Client.HSet(ctx, twoFactorChallengeKey(token), externalChallengeField, pending).Err(); err != nil {
		zap.L().Error("failed to store the single sign-on challenge", zap.Error(err))
		return "", status.Error(codes.Internal, "failed to create the challenge")
	}
	return token, nil
}

func linkIdentity(userID uuid.UUID, req *authpb.GenerateExternalTokenRequest) error {
	if err := repositories.R().LinkIdentity(userID, req.GetIssuer(), req.GetSubject()); err != nil {
		zap.L().Error("LinkIdentity", zap.Error(err))
		return status.Error(codes.Internal, "identity-unavailable")
	}
	return nil
}

// dropCredentials removes every local access to an account: its password (replaced by a random one), sessions and
// personal access tokens. Any failure stops the login: the identity is not linked yet, so the next one tries again.
func (s *AuthService) dropCredentials(ctx context.Context, userID uuid.UUID) error {
	password, err := randomPassword()
	if err != nil {
		return err
	}
	if _, err = s.userClient.UpdateUserPassword(grpcutil.AddUserIDToContextMetadata(ctx, userID.String()), &userpb.UpdateUserPasswordRequest{
		Id: userID.String(), Password: password, Confirmation: password,
	}); err != nil {
		zap.L().Error("failed to drop the password", zap.Error(err))
		return err
	}
	if _, err = repositories.R().RevokeOtherSessions(userID, uuid.Nil); err != nil {
		zap.L().Error("failed to revoke the sessions", zap.Error(err))
		return status.Error(codes.Internal, "failed to revoke the sessions")
	}
	if err = repositories.R().RevokeAllMCPTokens(userID); err != nil {
		zap.L().Error("failed to revoke the tokens", zap.Error(err))
		return status.Error(codes.Internal, "failed to revoke the tokens")
	}
	notifications.Notify(userID, models.NotificationPasswordChange, nil)
	return nil
}

func randomPassword() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", status.Error(codes.Internal, "random-unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// createExternalUser creates the account of an SSO user, with a random password nobody knows
// (the user can still set one through the forgotten password flow)
func (s *AuthService) createExternalUser(ctx context.Context, req *authpb.GenerateExternalTokenRequest, email string) (*userpb.GetByEmailResponse, error) {
	if err := requireExternalSignupEnabled(); err != nil {
		return nil, err
	}

	password, err := randomPassword()
	if err != nil {
		return nil, err
	}

	created, err := s.userClient.CreateUser(ctx, &userpb.CreateUserRequest{
		Email:        email,
		Password:     password,
		Confirmation: password,
		Checkbox:     true, // terms accepted through the identity provider login
		FirstName:    req.GetFirstName(),
		LastName:     req.GetLastName(),
	})
	if err != nil {
		zap.L().Error("failed to create external user", zap.Error(err))
		return nil, err
	}
	return &userpb.GetByEmailResponse{User: created.GetUser()}, nil
}
