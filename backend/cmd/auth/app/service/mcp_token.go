package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/internal/audit"
	"github.com/Zapharaos/fihub-backend/internal/geoip"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/notifications"
	"github.com/Zapharaos/fihub-backend/internal/utils"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// MCPTokenPrefix is prepended to every personal access token (recognizable in configs and logs)
	MCPTokenPrefix = "fihub_mcp_"
	// mcpTokenRandomLength is the number of random characters following the prefix
	mcpTokenRandomLength = 40
	// DefaultMCPTokenName is used when the token has no name
	DefaultMCPTokenName = "MCP Token"
	// DefaultMCPTokenDays is the default lifetime of a token (0 = never expires)
	DefaultMCPTokenDays = 90
	// MaxMCPTokenDays is the maximum lifetime of a token
	MaxMCPTokenDays = 365
)

func isPersonalAccessToken(token string) bool {
	return strings.HasPrefix(token, MCPTokenPrefix)
}

// hashToken returns the hex encoded HMAC-SHA256 of a token, keyed with a secret derived from the signing key
func (s *AuthService) hashToken(raw string) string {
	mac := hmac.New(sha256.New, append([]byte("fihub-mcp-token:"), s.signingKey...))
	mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil))
}

// validatePersonalAccessToken looks a personal access token up and checks it is active
func (s *AuthService) validatePersonalAccessToken(raw string) (models.MCPToken, error) {
	repository := repositories.R()
	if repository == nil {
		return models.MCPToken{}, status.Error(codes.Unavailable, "tokens unavailable")
	}
	token, found, err := repository.GetMCPTokenByHash(s.hashToken(raw))
	if err != nil {
		return models.MCPToken{}, status.Error(codes.Internal, err.Error())
	}
	if !found || !token.IsActive(time.Now()) {
		return models.MCPToken{}, status.Error(codes.Unauthenticated, "invalid token")
	}
	if err = repository.TouchMCPToken(token.ID); err != nil {
		zap.L().Warn("failed to update the token usage", zap.Error(err))
	}
	return token, nil
}

// retentionDays is the number of days the traces of the usage of a token are kept, as the audit events
func retentionDays() int {
	if days := viper.GetInt("AUDIT_RETENTION_DAYS"); days > 0 {
		return days
	}
	return audit.DefaultRetentionDays
}

// network returns the network of an address: the /64 for IPv6, whose devices often change their address, else the address
func network(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if addr = addr.Unmap().WithZone(""); addr.Is6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}
	return addr.String()
}

// logMCPAccess records in the audit trail the first use of a token from a network (best effort)
func logMCPAccess(token models.MCPToken, userAgent, ip string) {
	if ip == "" {
		return
	}
	userAgent, ip = truncate(userAgent, maxUserAgentLength), truncate(ip, maxIPLength)
	added, err := repositories.R().AddMCPTokenNetwork(token.ID, network(ip), retentionDays())
	if err != nil {
		zap.L().Warn("failed to record the network of the token", zap.Error(err))
	}
	if !added {
		return
	}
	metadata, _ := json.Marshal(map[string]string{"token_name": token.Name})
	audit.Log(models.AuditEvent{
		UserID:       &token.UserID,
		EventType:    models.AuditMCPAccess,
		ResourceType: "mcp_token",
		ResourceID:   token.ID.String(),
		Status:       models.AuditStatusSuccess,
		IPAddress:    ip,
		UserAgent:    userAgent,
		CountryCode:  geoip.R().CountryForIP(ip),
		Metadata:     metadata,
	})
}

func mcpTokenToProto(token models.MCPToken) *authpb.MCPToken {
	out := &authpb.MCPToken{
		Id:        token.ID.String(),
		Name:      token.Name,
		CreatedAt: timestamppb.New(token.CreatedAt),
	}
	if token.ExpiresAt != nil {
		out.ExpiresAt = timestamppb.New(*token.ExpiresAt)
	}
	if token.LastUsedAt != nil {
		out.LastUsedAt = timestamppb.New(*token.LastUsedAt)
	}
	if token.RevokedAt != nil {
		out.RevokedAt = timestamppb.New(*token.RevokedAt)
	}
	return out
}

// ListMCPTokens lists the active personal access tokens of a user
func (s *AuthService) ListMCPTokens(ctx context.Context, req *authpb.ListMCPTokensRequest) (*authpb.ListMCPTokensResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid user ID")
	}
	repository := repositories.R()
	if repository == nil {
		return nil, status.Error(codes.Unavailable, "tokens unavailable")
	}

	tokens, err := repository.ListMCPTokens(userID)
	if err != nil {
		zap.L().Error("failed to list tokens", zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}
	usage, err := repository.ListMCPUsage(userID)
	if err != nil {
		// the user must still be able to see and revoke the tokens
		zap.L().Error("failed to list the usage of the tokens", zap.Error(err))
	}
	response := &authpb.ListMCPTokensResponse{Tokens: make([]*authpb.MCPToken, len(tokens))}
	for i, token := range tokens {
		response.Tokens[i] = mcpTokenToProto(token)
		for _, u := range usage {
			if u.TokenID == token.ID {
				response.Tokens[i].Usage = append(response.Tokens[i].Usage, &authpb.MCPToolUsage{
					Tool: u.Tool, Calls: u.Calls, Errors: u.Errors, Today: u.Today, LastCalledAt: timestamppb.New(u.LastCalledAt),
				})
			}
		}
	}
	return response, nil
}

// RecordMCPUsage counts a call of an MCP tool
func (s *AuthService) RecordMCPUsage(ctx context.Context, req *authpb.RecordMCPUsageRequest) (*authpb.RecordMCPUsageResponse, error) {
	tokenID, err := uuid.Parse(req.GetTokenId())
	if err != nil || req.GetTool() == "" {
		return nil, status.Error(codes.InvalidArgument, "Invalid token ID or tool")
	}
	repository := repositories.R()
	if repository == nil {
		return nil, status.Error(codes.Unavailable, "tokens unavailable")
	}
	if err = repository.RecordMCPUsage(tokenID, req.GetTool(), req.GetFailed(), retentionDays()); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.RecordMCPUsageResponse{}, nil
}

// CreateMCPToken creates a personal access token: the plaintext is only returned here
func (s *AuthService) CreateMCPToken(ctx context.Context, req *authpb.CreateMCPTokenRequest) (*authpb.CreateMCPTokenResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid user ID")
	}
	repository := repositories.R()
	if repository == nil {
		return nil, status.Error(codes.Unavailable, "tokens unavailable")
	}
	if s.signingKey == nil {
		return nil, status.Error(codes.FailedPrecondition, "signing key is nil")
	}

	name := strings.TrimSpace(req.GetName())
	if name == "" {
		name = DefaultMCPTokenName
	}
	if len([]rune(name)) > models.MCPTokenNameMaxLength {
		return nil, status.Error(codes.InvalidArgument, models.ErrMCPTokenNameInvalid.Error())
	}

	days := DefaultMCPTokenDays
	if req.ExpiresDays != nil {
		days = int(req.GetExpiresDays())
	}
	if days < 0 {
		days = 0
	}
	if days > MaxMCPTokenDays {
		days = MaxMCPTokenDays
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	plaintext := MCPTokenPrefix + utils.RandString(mcpTokenRandomLength)
	token := models.MCPToken{
		ID:        uuid.New(),
		UserID:    userID,
		Name:      name,
		TokenHash: s.hashToken(plaintext),
		CreatedAt: now,
	}
	if days > 0 {
		expiresAt := now.AddDate(0, 0, days)
		token.ExpiresAt = &expiresAt
	}

	if err = repository.CreateMCPToken(token); err != nil {
		zap.L().Error("failed to create token", zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}

	notifications.Notify(userID, models.NotificationMCPTokenNew, map[string]string{"name": name})
	return &authpb.CreateMCPTokenResponse{Token: mcpTokenToProto(token), Plaintext: plaintext}, nil
}

// RevokeMCPToken revokes a personal access token of a user
func (s *AuthService) RevokeMCPToken(ctx context.Context, req *authpb.RevokeMCPTokenRequest) (*authpb.RevokeMCPTokenResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid user ID")
	}
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid token ID")
	}
	repository := repositories.R()
	if repository == nil {
		return nil, status.Error(codes.Unavailable, "tokens unavailable")
	}

	if err = repository.RevokeMCPToken(userID, id); err != nil {
		if err == models.ErrMCPTokenNotFound {
			return nil, status.Error(codes.NotFound, err.Error())
		}
		zap.L().Error("failed to revoke token", zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.RevokeMCPTokenResponse{Success: true}, nil
}
