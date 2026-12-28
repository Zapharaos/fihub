package app

import (
	"github.com/Zapharaos/fihub-backend/internal/database"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// InitPostgres init the postgres database.
func InitPostgres() bool {
	// Connect to Postgres
	postgres := database.NewPostgresDB(database.NewSqlDatabase(database.SqlCredentials{
		Host:     viper.GetString("POSTGRES_HOST"),
		Port:     viper.GetString("POSTGRES_PORT"),
		User:     viper.GetString("POSTGRES_USER"),
		Password: viper.GetString("POSTGRES_PASSWORD"),
		DbName:   viper.GetString("POSTGRES_DB"),
		SslMode:  viper.GetString("POSTGRES_SSLMODE"),
	}))

	// Verify connection
	if postgres.IsHealthy() {
		database.DB().SetPostgres(postgres)
		return true
	}
	return false
}

// InitRedis init the redis database. It returns whether Redis is reachable; the client reconnects by itself otherwise.
func InitRedis() bool {
	// Redis stores OTP hashes and requests: it must be password protected in production
	if viper.GetString("APP_ENV") == "production" && viper.GetString("REDIS_PASSWORD") == "" {
		zap.L().Fatal("REDIS_PASSWORD must be set in production")
	}

	// Connect to Redis
	redis := database.NewRedisDB()

	database.DB().SetRedis(redis)

	// Verify connection
	return redis.IsHealthy()
}
