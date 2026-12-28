package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"github.com/Zapharaos/fihub-backend/cmd/auth/app/otp"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/gen/go/userpb"
	"github.com/Zapharaos/fihub-backend/internal/database"
	"github.com/Zapharaos/fihub-backend/internal/grpcutil"
	"github.com/Zapharaos/fihub-backend/internal/mail"
	"github.com/Zapharaos/fihub-backend/internal/utils"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"golang.org/x/text/language"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"strings"
	"time"
)

func (s *AuthService) findUserIdentifiers(ctx context.Context, req *authpb.GenerateOTPRequest) (string, string, error) {

	switch req.Purpose {
	case authpb.OtpPurpose_PASSWORD_RESET:
		// Must include email in request and find userID from db with email

		// Verify if the user exists
		response, err := s.userClient.GetByEmail(ctx, &userpb.GetByEmailRequest{
			Email: req.GetIdentifier(),
		})
		if err != nil {
			zap.L().Error("userClient.GetByEmail", zap.Error(err))
			return "", "", err
		}
		if response.GetUser() == nil || response.GetUser().GetEmail() == "" || response.GetUser().GetId() == "" {
			return "", "", status.Error(codes.NotFound, otp.ErrSilentPrivate.Error())
		}

		// Return the identifiers as user email and user ID
		return response.GetUser().GetEmail(), response.GetUser().GetId(), nil

	case authpb.OtpPurpose_PASSWORD_CHANGE, authpb.OtpPurpose_EMAIL_CHANGE:
		// Must retrieve user email using his ID, should be provided by API service context as identifier here

		// Propagate metadata from the incoming context to the outgoing context
		ctx = grpcutil.PropagateContextMetadata(ctx)

		// Retrieve the user
		response, err := s.userClient.GetUser(ctx, &userpb.GetUserRequest{
			Id: req.GetIdentifier(),
		})
		if err != nil {
			zap.L().Error("userClient.GetUser", zap.Error(err))
			return "", "", err
		}
		if response.GetUser() == nil || response.GetUser().GetEmail() == "" || response.GetUser().GetId() == "" {
			return "", "", status.Error(codes.NotFound, otp.ErrSilentPrivate.Error())
		}

		// Return the identifiers as user email and user ID
		return response.GetUser().GetEmail(), response.GetUser().GetId(), nil

	case authpb.OtpPurpose_USER_SIGNUP:
		if err := requireSignupEnabled(); err != nil {
			return "", "", err
		}

		// Must assure that the provided email is not already associated with a user

		// Verify if the user exists
		response, err := s.userClient.GetByEmail(ctx, &userpb.GetByEmailRequest{
			Email: req.GetIdentifier(),
		})
		if err != nil {
			st, ok := status.FromError(err)
			if ok && (st.Code() == codes.NotFound) {
				// If the user does not exist, return the identifiers as email for both fields
				// It is valid for signup and user misses an id yet
				return req.GetIdentifier(), req.GetIdentifier(), nil
			}

			zap.L().Error("userClient.GetByEmail", zap.Error(err))
			return "", "", err
		}

		// If the user exists, return an error
		if response.GetUser() != nil {
			return "", "", status.Error(codes.AlreadyExists, otp.ErrSilentPrivate.Error())
		}

		// Return the identifiers as user email in both fields
		// It is valid for signup and user misses an id yet
		return req.GetIdentifier(), req.GetIdentifier(), nil

	default:
		return "", "", status.Error(codes.InvalidArgument, otp.ErrArgumentInvalid.Error())
	}
}

func (s *AuthService) setupForFinalRequest(ctx context.Context, purpose authpb.OtpPurpose, identifier string) (*authpb.ValidateOTPResponse, error) {
	// Prepare next step data
	requestID := uuid.New().String()
	requestTimeLimit := otp.GetFinalRequestTimeLimit()
	requestKey := otp.BuildOtpRequestKey(identifier, purpose)

	// Prepare pipeline to store request ID and delete OTP
	pipe := database.DB().Redis().Client.TxPipeline()
	pipe.Del(ctx, otp.BuildOtpKey(identifier, purpose))
	pipe.SetEx(ctx, requestKey, requestID, requestTimeLimit)

	// Execute pipeline
	if _, err := pipe.Exec(ctx); err != nil {
		zap.L().Error("failed to store request ID", zap.Error(err))
		return nil, status.Error(codes.Internal, "failed to store request ID")
	}

	return &authpb.ValidateOTPResponse{
		RequestId: requestID,
		ExpiresAt: timestamppb.New(time.Now().Add(requestTimeLimit)),
	}, nil
}

// usesAuthenticator reports whether the verification code of a purpose comes from the authenticator app instead of an email.
// It applies to the operations of an authenticated user (identifier = user ID) having two-factor authentication enabled.
// Purposes where the user cannot prove a session (signup, forgotten password) keep the email code
// (the forgotten password asks for the authenticator code afterwards, see VerifyPasswordResetTwoFactor).
// An unreadable status is an error: falling back to the email code would bypass the second factor.
func (s *AuthService) usesAuthenticator(purpose authpb.OtpPurpose, identifier string) (bool, error) {
	if purpose != authpb.OtpPurpose_PASSWORD_CHANGE && purpose != authpb.OtpPurpose_EMAIL_CHANGE {
		return false, nil
	}
	userID, err := uuid.Parse(identifier)
	if err != nil {
		return false, nil
	}
	enabled, err := IsTwoFactorEnabled(userID)
	if err != nil {
		zap.L().Error("failed to check two-factor authentication", zap.Error(err))
	}
	return enabled, err
}

// isPublicPurpose reports whether anybody can request the code: the response must not tell which emails have an account
func isPublicPurpose(purpose authpb.OtpPurpose) bool {
	return purpose == authpb.OtpPurpose_PASSWORD_RESET || purpose == authpb.OtpPurpose_USER_SIGNUP
}

// decoyIdentifier is what the caller receives instead of an existing account: the email itself for a signup, as for a
// free address, or a stable fake user ID for a forgotten password.
func (s *AuthService) decoyIdentifier(purpose authpb.OtpPurpose, email string) string {
	if purpose == authpb.OtpPurpose_USER_SIGNUP {
		return email
	}
	mac := hmac.New(sha256.New, append([]byte("fihub-decoy-user:"), s.signingKey...))
	mac.Write([]byte(strings.ToLower(email)))
	id, _ := uuid.FromBytes(mac.Sum(nil)[:16])
	id[6], id[8] = id[6]&0x0f|0x40, id[8]&0x3f|0x80 // same version and variant as the real ones
	return id.String()
}

// GenerateOTP generates a one-time password (OTP) for the user
func (s *AuthService) GenerateOTP(ctx context.Context, req *authpb.GenerateOTPRequest) (*authpb.GenerateOTPResponse, error) {
	// Retrieve the user identifiers based on the request purpose
	userEmail, identifier, err := s.findUserIdentifiers(ctx, req)
	decoy := false
	if code := status.Code(err); code == codes.AlreadyExists || code == codes.NotFound {
		if !isPublicPurpose(req.GetPurpose()) {
			return &authpb.GenerateOTPResponse{}, nil
		}
		// Go on as usual, with a code nobody receives: the response does not tell whether the account exists
		decoy, identifier = true, s.decoyIdentifier(req.GetPurpose(), req.GetIdentifier())
	} else if err != nil {
		return nil, err
	}

	// Two-factor authentication replaces the email code for an authenticated user: the code comes from the authenticator app
	authenticator, err := s.usesAuthenticator(req.GetPurpose(), identifier)
	if err != nil {
		return nil, err
	}
	if authenticator {
		return &authpb.GenerateOTPResponse{Identifier: identifier, Method: OTPMethodTOTP}, nil
	}

	// Check for existing OTP with identifier and purpose
	otpKey := otp.BuildOtpKey(identifier, req.GetPurpose())
	ttl, err := otp.GetTtlForRedisKey(ctx, otpKey)
	if err != nil {
		zap.L().Error("failed to get OTP expiration", zap.Error(err))
		return nil, err
	}
	if ttl > 0 {
		// If an OTP already exists, return the existing OTP expiration time
		return &authpb.GenerateOTPResponse{
			Identifier: identifier,
			ExpiresAt:  timestamppb.New(time.Now().Add(ttl)),
			Error:      proto.String(otp.ErrRequestActive),
			Method:     OTPMethodEmail,
		}, nil
	}

	// Prepare OTP data
	otpTimeLimit := otp.GetOtpTimeLimit()
	expiresAt := timestamppb.New(time.Now().Add(otpTimeLimit))
	otpValue, otpHash := otp.Generate()
	if decoy {
		// Not the hash of a code: no input can match it
		otpHash = []byte("decoy")
	}

	// Store OTP in Redis
	err = otp.StoreOtp(ctx, identifier, req.GetPurpose(), otpHash, otpTimeLimit)
	if err != nil {
		zap.L().Error("failed to store OTP", zap.Error(err))
		return nil, status.Error(codes.Internal, "failed to store OTP")
	}

	response := &authpb.GenerateOTPResponse{
		Identifier: identifier,
		ExpiresAt:  expiresAt,
		Method:     OTPMethodEmail,
	}
	switch {
	case decoy:
		return response, nil
	case viper.GetString("APP_ENV") != "production":
		// Debug mode: log the OTP value and skip sending email
		zap.L().Info("OTP generated (debug mode)", zap.String("identifier", identifier), zap.String("otp", otpValue), zap.String("limit", otpTimeLimit.String()))
		return response, nil
	case isPublicPurpose(req.GetPurpose()):
		// In the background: neither the time taken by the email provider nor its failure tells that the account exists
		background := context.WithoutCancel(ctx)
		go utils.Safely("otp email", func() {
			_ = sendOtpEmail(background, otpKey, userEmail, req.GetLanguage(), otpValue, otpTimeLimit)
		})
		return response, nil
	}
	if err = sendOtpEmail(ctx, otpKey, userEmail, req.GetLanguage(), otpValue, otpTimeLimit); err != nil {
		return nil, err
	}
	return response, nil
}

// sendOtpEmail sends a code, and deletes it when the email could not be sent so that another one can be requested
func sendOtpEmail(ctx context.Context, otpKey, email, lang, otpValue string, lifetime time.Duration) error {
	userLanguage, err := language.Parse(lang)
	if err != nil {
		userLanguage = language.English
	}
	subject, plainTextContent, htmlContent, err := otp.BuildOtpEmailContents(userLanguage, otpValue, lifetime)
	if err == nil {
		err = mail.Send(email, subject, plainTextContent, htmlContent)
	}
	if err != nil {
		otp.CleanupRedisKey(ctx, otpKey)
		zap.L().Error("Failed to send OTP email", zap.Error(err))
		return status.Error(codes.Internal, "failed to send OTP email")
	}
	return nil
}

// ValidateOTP validates the one-time password (OTP) for the user
func (s *AuthService) ValidateOTP(ctx context.Context, req *authpb.ValidateOTPRequest) (*authpb.ValidateOTPResponse, error) {
	var identifier string
	switch req.Purpose {
	case authpb.OtpPurpose_PASSWORD_CHANGE, authpb.OtpPurpose_PASSWORD_RESET, authpb.OtpPurpose_USER_SIGNUP, authpb.OtpPurpose_EMAIL_CHANGE:
		// User must include his identifier in request
		identifier = req.GetIdentifier()
	default:
		return nil, status.Error(codes.InvalidArgument, otp.ErrArgumentInvalid.Error())
	}

	// Validate the code: from the authenticator app when two-factor authentication replaces the email code
	authenticator, err := s.usesAuthenticator(req.GetPurpose(), identifier)
	if err != nil {
		return nil, err
	}
	if authenticator {
		userID, _ := uuid.Parse(identifier)
		if err := verifyTOTP(userID, req.GetOtp()); err != nil {
			if status.Code(err) == codes.InvalidArgument {
				return nil, status.Error(codes.InvalidArgument, otp.ErrOtpInvalid.Error())
			}
			return nil, err
		}
	} else if err := otp.IsOtpValid(ctx, req.GetPurpose(), identifier, req.GetOtp()); err != nil {
		return nil, err
	}

	// Forgotten password: the email code alone is not enough when two-factor authentication is enabled
	if req.GetPurpose() == authpb.OtpPurpose_PASSWORD_RESET {
		if userID, err := uuid.Parse(identifier); err == nil {
			enabled, err := IsTwoFactorEnabled(userID)
			if err != nil {
				return nil, err
			}
			if enabled {
				return startPasswordResetTwoFactor(ctx, identifier)
			}
		}
	}

	// Setup for the final request
	return s.setupForFinalRequest(ctx, req.GetPurpose(), identifier)
}
