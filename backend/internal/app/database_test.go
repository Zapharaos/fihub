package app

import (
	"github.com/Zapharaos/fihub-backend/internal/database"
	"github.com/Zapharaos/fihub-backend/test"
	"github.com/alicebob/miniredis/v2"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

// TestInitPostgres tests the InitPostgres function to ensure that it correctly initializes the database.
// This test only verifies the database.
func TestInitPostgres(t *testing.T) {
	// Create a full test suite
	ts := test.TestSuite{}
	_ = ts.CreateFullTestSuite(t)
	defer ts.CleanTestSuite(t)

	InitPostgres()

	// Assertions to verify Database initialization
	assert.NotNil(t, database.DB())
	assert.NotNil(t, database.DB().Postgres())
}

// TestInitRedis tests the InitRedis function to ensure that it correctly initializes the database.
// This test only verifies the database.
func TestInitRedis(t *testing.T) {
	// Create a full test suite
	ts := test.TestSuite{}
	_ = ts.CreateFullTestSuite(t)
	defer ts.CleanTestSuite(t)

	InitRedis()

	// Assertions to verify Database initialization
	assert.NotNil(t, database.DB())
	assert.NotNil(t, database.DB().Redis())
}

// TestInitRedis_DownAtStartup checks that the client survives an unreachable Redis and connects once it is back
func TestInitRedis_DownAtStartup(t *testing.T) {
	defer database.ReplaceGlobals(database.Databases{})()
	server := miniredis.RunT(t)
	for key, value := range map[string]string{"REDIS_HOST": server.Host(), "REDIS_PORT": server.Port()} {
		previous := viper.Get(key)
		viper.Set(key, value)
		defer viper.Set(key, previous)
	}
	server.Close()

	assert.False(t, InitRedis())
	client := database.DB().Redis().Client
	require.NotNil(t, client)
	defer func() { _ = client.Close() }()
	assert.Error(t, client.Get(t.Context(), "key").Err(), "an error, not a panic")

	require.NoError(t, server.Restart())
	assert.True(t, database.DB().Redis().IsHealthy())
}
