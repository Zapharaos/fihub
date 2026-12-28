package grpcutil

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestCheckInternalToken(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"

	assert.Error(t, checkInternalToken(context.Background(), token), "no metadata")

	bad := metadata.NewIncomingContext(context.Background(), metadata.Pairs(internalTokenMetadataKey, "wrong"))
	assert.Error(t, checkInternalToken(bad, token), "wrong token")

	good := metadata.NewIncomingContext(context.Background(), metadata.Pairs(internalTokenMetadataKey, token))
	assert.NoError(t, checkInternalToken(good, token), "valid token")
}

func TestWithInternalTokenOverridesPropagatedValue(t *testing.T) {
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(internalTokenMetadataKey, "spoofed", "user_id", "u1"))
	ctx = withInternalToken(ctx, "real")
	md, _ := metadata.FromOutgoingContext(ctx)
	assert.Equal(t, []string{"real"}, md.Get(internalTokenMetadataKey))
	assert.Equal(t, []string{"u1"}, md.Get("user_id"))
}

func TestIsExemptMethod(t *testing.T) {
	assert.True(t, isExemptMethod("/grpc.health.v1.Health/Check"))
	assert.False(t, isExemptMethod("/transaction.TransactionService/GetTransaction"))
}

// The panic of a handler is an error for its caller, not the end of the process
func TestRecoverInterceptors(t *testing.T) {
	_, err := recoverUnary(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Unary"},
		func(context.Context, any) (any, error) { panic("boom") })
	assert.Equal(t, codes.Internal, status.Code(err))

	err = recoverStream(nil, nil, &grpc.StreamServerInfo{FullMethod: "/svc/Stream"},
		func(any, grpc.ServerStream) error { panic("boom") })
	assert.Equal(t, codes.Internal, status.Code(err))
}
