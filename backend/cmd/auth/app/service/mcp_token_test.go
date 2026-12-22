package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/internal/audit"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/notifications"
	"github.com/Zapharaos/fihub-backend/test/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestCreateMCPToken tests that only the hash of the token is stored and the plaintext returned once
func TestCreateMCPToken(t *testing.T) {
	userID := uuid.New()
	ctrl := gomock.NewController(t)
	repository := mocks.NewAuthRepository(ctrl)
	notificationRepository := mocks.NewNotificationRepository(ctrl)
	notificationRepository.EXPECT().ListRules(gomock.Any()).Return(nil, nil).AnyTimes()
	t.Cleanup(repositories.ReplaceGlobals(repository))
	t.Cleanup(notifications.ReplaceGlobals(notificationRepository))
	service := newTestService()

	var stored models.MCPToken
	repository.EXPECT().CreateMCPToken(gomock.Any()).DoAndReturn(func(token models.MCPToken) error {
		stored = token
		return nil
	})
	notificationRepository.EXPECT().Create(userID, models.NotificationMCPTokenNew, gomock.Any()).Return(nil)

	days := int32(30)
	response, err := service.CreateMCPToken(context.Background(), &authpb.CreateMCPTokenRequest{
		UserId: userID.String(), Name: "  Claude  ", ExpiresDays: &days,
	})
	assert.NoError(t, err)
	assert.True(t, strings.HasPrefix(response.GetPlaintext(), MCPTokenPrefix))
	assert.Equal(t, "Claude", response.GetToken().GetName())
	assert.Equal(t, service.hashToken(response.GetPlaintext()), stored.TokenHash)
	assert.NotContains(t, stored.TokenHash, response.GetPlaintext())
	assert.NotNil(t, stored.ExpiresAt)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 30), *stored.ExpiresAt, time.Minute)

	// Name too long
	_, err = service.CreateMCPToken(context.Background(), &authpb.CreateMCPTokenRequest{
		UserId: userID.String(), Name: strings.Repeat("x", models.MCPTokenNameMaxLength+1),
	})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// TestValidateToken_PersonalAccessToken tests the acceptance of personal access tokens
func TestValidateToken_PersonalAccessToken(t *testing.T) {
	userID := uuid.New()
	service := newTestService()
	raw := MCPTokenPrefix + "abcdef"
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	active := models.MCPToken{ID: uuid.New(), UserID: userID}

	tests := []struct {
		name     string
		token    models.MCPToken
		found    bool
		wantCode codes.Code
	}{
		{"active", active, true, codes.OK},
		{"not expired", models.MCPToken{ID: uuid.New(), UserID: userID, ExpiresAt: &future}, true, codes.OK},
		{"expired", models.MCPToken{ID: uuid.New(), UserID: userID, ExpiresAt: &past}, true, codes.Unauthenticated},
		{"revoked", models.MCPToken{ID: uuid.New(), UserID: userID, RevokedAt: &past}, true, codes.Unauthenticated},
		{"unknown", models.MCPToken{}, false, codes.Unauthenticated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repository := mocks.NewAuthRepository(ctrl)
			t.Cleanup(repositories.ReplaceGlobals(repository))
			repository.EXPECT().GetMCPTokenByHash(service.hashToken(raw)).Return(tt.token, tt.found, nil)
			if tt.wantCode == codes.OK {
				repository.EXPECT().TouchMCPToken(tt.token.ID).Return(nil)
			}

			response, err := service.ValidateToken(context.Background(), &authpb.ValidateTokenRequest{Token: raw})
			if tt.wantCode == codes.OK {
				assert.NoError(t, err)
				assert.Equal(t, userID.String(), response.GetUserId())
				assert.True(t, response.GetPersonalAccessToken())
				assert.Equal(t, tt.token.ID.String(), response.GetTokenId())
				assert.Empty(t, response.GetSessionId())
				return
			}
			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

// TestMCPUsage tests the recording of a call and the usage given with each token
func TestMCPUsage(t *testing.T) {
	userID, used, unused := uuid.New(), uuid.New(), uuid.New()
	repository := mocks.NewAuthRepository(gomock.NewController(t))
	t.Cleanup(repositories.ReplaceGlobals(repository))
	service, ctx := newTestService(), context.Background()

	repository.EXPECT().RecordMCPUsage(used, "account_list", true, 365).Return(nil)
	_, err := service.RecordMCPUsage(ctx, &authpb.RecordMCPUsageRequest{TokenId: used.String(), Tool: "account_list", Failed: true})
	assert.NoError(t, err)
	_, err = service.RecordMCPUsage(ctx, &authpb.RecordMCPUsageRequest{Tool: "account_list"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	repository.EXPECT().ListMCPTokens(userID).Return([]models.MCPToken{{ID: unused}, {ID: used}}, nil).Times(2)
	repository.EXPECT().ListMCPUsage(userID).Return([]models.MCPToolUsage{{TokenID: used, Tool: "account_list", Calls: 3, Errors: 1, Today: 2}}, nil)
	response, err := service.ListMCPTokens(ctx, &authpb.ListMCPTokensRequest{UserId: userID.String()})
	assert.NoError(t, err)
	assert.Empty(t, response.GetTokens()[0].GetUsage())
	assert.Len(t, response.GetTokens()[1].GetUsage(), 1)
	assert.Equal(t, int64(2), response.GetTokens()[1].GetUsage()[0].GetToday())

	// the tokens stay visible (and revocable) without their usage
	repository.EXPECT().ListMCPUsage(userID).Return(nil, assert.AnError)
	response, err = service.ListMCPTokens(ctx, &authpb.ListMCPTokensRequest{UserId: userID.String()})
	assert.NoError(t, err)
	assert.Len(t, response.GetTokens(), 2)
}

// TestMCPAccess tests that only the first use of a token from a network is recorded in the audit trail
func TestMCPAccess(t *testing.T) {
	ctrl := gomock.NewController(t)
	repository, auditRepository := mocks.NewAuthRepository(ctrl), mocks.NewAuditRepository(ctrl)
	t.Cleanup(repositories.ReplaceGlobals(repository))
	t.Cleanup(audit.ReplaceGlobals(auditRepository))
	service, raw := newTestService(), MCPTokenPrefix+"abcdef"
	token := models.MCPToken{ID: uuid.New(), UserID: uuid.New(), Name: "Claude"}
	repository.EXPECT().GetMCPTokenByHash(gomock.Any()).Return(token, true, nil).AnyTimes()
	repository.EXPECT().TouchMCPToken(token.ID).Return(nil).AnyTimes()

	for _, tt := range []struct {
		ip, network string
		added       bool
		err         error
	}{
		{"203.0.113.7", "203.0.113.7", true, nil},
		{"::ffff:203.0.113.7", "203.0.113.7", false, nil},
		{"2001:db8:1:2:aaaa::1", "2001:db8:1:2::/64", true, nil},
		{"203.0.113.8", "203.0.113.8", false, assert.AnError},
	} {
		repository.EXPECT().AddMCPTokenNetwork(token.ID, tt.network, 365).Return(tt.added, tt.err)
		if tt.added {
			auditRepository.EXPECT().Create(gomock.Any()).DoAndReturn(func(event models.AuditEvent) error {
				assert.Equal(t, models.AuditMCPAccess, event.EventType)
				assert.Equal(t, token.UserID, *event.UserID)
				assert.Equal(t, token.ID.String(), event.ResourceID)
				assert.Equal(t, tt.ip, event.IPAddress)
				assert.JSONEq(t, `{"token_name":"Claude"}`, string(event.Metadata))
				return nil
			})
		}
		_, err := service.ValidateToken(context.Background(), &authpb.ValidateTokenRequest{Token: raw, IpAddress: tt.ip})
		assert.NoError(t, err, "a failure must not refuse the token")
	}
}

// TestRevokeMCPToken tests the revocation of a token
func TestRevokeMCPToken(t *testing.T) {
	userID, id := uuid.New(), uuid.New()
	ctrl := gomock.NewController(t)
	repository := mocks.NewAuthRepository(ctrl)
	t.Cleanup(repositories.ReplaceGlobals(repository))
	service := newTestService()

	repository.EXPECT().RevokeMCPToken(userID, id).Return(nil)
	_, err := service.RevokeMCPToken(context.Background(), &authpb.RevokeMCPTokenRequest{UserId: userID.String(), Id: id.String()})
	assert.NoError(t, err)

	repository.EXPECT().RevokeMCPToken(userID, id).Return(models.ErrMCPTokenNotFound)
	_, err = service.RevokeMCPToken(context.Background(), &authpb.RevokeMCPTokenRequest{UserId: userID.String(), Id: id.String()})
	assert.Equal(t, codes.NotFound, status.Code(err))
}
