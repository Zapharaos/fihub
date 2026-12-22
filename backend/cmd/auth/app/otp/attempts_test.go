package otp

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/gen/go/authpb"
	"github.com/Zapharaos/fihub-backend/internal/database"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestIsOtpValid_Attempts checks that wrong guesses block a code, that only a new code resets them,
// and that the counter expires
func TestIsOtpValid_Attempts(t *testing.T) {
	server := miniredis.RunT(t)
	databases := database.Databases{}
	databases.SetRedis(database.RedisDB{Client: redis.NewClient(&redis.Options{Addr: server.Addr()})})
	restore := database.ReplaceGlobals(databases)
	t.Cleanup(func() {
		database.DB().CloseAll()
		restore()
	})

	ctx := context.Background()
	purpose := authpb.OtpPurpose_PASSWORD_RESET
	guess := func(identifier, code string) codes.Code {
		return status.Code(IsOtpValid(ctx, purpose, identifier, code))
	}
	require.NoError(t, StoreOtp(ctx, "user", purpose, hash("123456"), time.Minute))
	require.NoError(t, StoreOtp(ctx, "other", purpose, hash("123456"), time.Minute))

	for range maxOtpAttempts {
		assert.Equal(t, codes.InvalidArgument, guess("user", "000000"))
	}
	assert.Equal(t, codes.ResourceExhausted, guess("user", "123456"), "the right code is refused too")
	assert.True(t, server.Exists(BuildOtpKey("user", purpose)), "no new code can be requested before the expiry")
	assert.Positive(t, server.TTL(buildOtpAttemptsKey("user", purpose)))
	assert.Equal(t, codes.OK, guess("other", "123456"), "other users are not affected")

	// A new code starts over, and its last attempt still counts
	require.NoError(t, StoreOtp(ctx, "user", purpose, hash("654321"), time.Minute))
	for range maxOtpAttempts - 1 {
		assert.Equal(t, codes.InvalidArgument, guess("user", "000000"))
	}
	assert.Equal(t, codes.OK, guess("user", "654321"))
}
