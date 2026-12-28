package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/database"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// loginAccountAttempts is the number of password checks accepted per email and window, whatever the IP addresses.
	// It is above what a user mistypes: anybody knowing an email can use it up and lock the login for the window.
	loginAccountAttempts = 20
	loginAccountWindow   = 15 * time.Minute
)

var ErrLoginTooManyAttempts = errors.New("login-too-many-attempts")

// loginAttemptsKey identifies an email, existing or not: the limit does not tell whether the account exists
func loginAttemptsKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return "login:attempts:" + hex.EncodeToString(sum[:])
}

// countLoginAttempt counts a password check before it is done: concurrent guesses cannot exceed the limit.
// Without Redis the login still works, under the per IP limit of the API only.
func countLoginAttempt(ctx context.Context, email string) error {
	client := database.DB().Redis().Client
	if client == nil {
		return nil
	}
	key := loginAttemptsKey(email)
	pipe := client.TxPipeline()
	pipe.SetNX(ctx, key, 0, loginAccountWindow)
	attempts := pipe.Incr(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		zap.L().Warn("failed to count the login attempt", zap.Error(err))
		return nil
	}
	if attempts.Val() > loginAccountAttempts {
		return status.Error(codes.ResourceExhausted, ErrLoginTooManyAttempts.Error())
	}
	return nil
}

// resetLoginAttempts forgets the attempts of an email once its password is right
func resetLoginAttempts(ctx context.Context, email string) {
	client := database.DB().Redis().Client
	if client == nil {
		return
	}
	if err := client.Del(ctx, loginAttemptsKey(email)).Err(); err != nil {
		zap.L().Warn("failed to reset the login attempts", zap.Error(err))
	}
}
