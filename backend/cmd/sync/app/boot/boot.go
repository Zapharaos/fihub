// Package boot wires the sync service, both as a microservice and inside the monolith.
package boot

import (
	"context"
	"errors"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/sync/app/repositories"
	"github.com/Zapharaos/fihub-backend/cmd/sync/app/service"
	"github.com/Zapharaos/fihub-backend/cmd/sync/app/worker"
	"github.com/Zapharaos/fihub-backend/gen/go/syncpb"
	"github.com/Zapharaos/fihub-backend/internal/database"
	"github.com/Zapharaos/fihub-backend/internal/metrics"
	"github.com/Zapharaos/fihub-backend/internal/notifications"
	"github.com/Zapharaos/fihub-backend/internal/settings"
	"github.com/Zapharaos/fihub-backend/internal/utils"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// ServiceName is the name of the sync service (configuration keys, health checks).
const ServiceName = "SYNC"

// Register registers the sync gRPC service on s and returns the function starting its
// workers and scheduler (which returns the function waiting for them to stop).
func Register(s *grpc.Server) func(ctx context.Context) func() {
	// Providers and synchronization engine
	registry := service.NewRegistry(providersConfig())
	engine := worker.New(registry, workerConfig())

	syncpb.RegisterSyncServiceServer(s, &service.Service{Engine: engine})

	metrics.Register(syncMetrics)

	return func(ctx context.Context) func() {
		wait := engine.Start(ctx)
		zap.L().Info("Started sync workers", zap.Int("workers", engine.Config.Workers),
			zap.Duration("interval", engine.Config.Interval))
		done := make(chan struct{})
		go flushNotifications(ctx, done)
		return func() { wait(); <-done }
	}
}

// syncMetrics is the metrics collector of the synchronizations
func syncMetrics(context.Context) ([]metrics.Metric, error) {
	repo := repositories.R()
	if repo == nil {
		return nil, errors.New("repository not available")
	}
	now := time.Now()
	stats, err := repo.Stats(now.Add(-24*time.Hour), now)
	if err != nil {
		return nil, err
	}
	runs := metrics.Metric{Name: "fihub_sync_runs_last_24h", Type: "gauge",
		Help: "Synchronizations created over the last 24 hours and finished, by outcome.", Samples: map[string]float64{}}
	for _, p := range stats.ByProvider {
		runs.Samples[metrics.Labels("provider", p.Key, "status", "success")] = float64(p.Success)
		runs.Samples[metrics.Labels("provider", p.Key, "status", "error")] = float64(p.Error)
	}
	return []metrics.Metric{runs}, nil
}

// flushNotifications sends the due external notifications (instant ones and digests) every minute
func flushNotifications(ctx context.Context, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			utils.Safely("notifications", func() { notifications.FlushDue(ctx, now) })
		}
	}
}

// providersConfig reads the configuration of the connectors
func providersConfig() service.ProvidersConfig {
	cfg := service.ProvidersConfig{
		BinanceBaseURL:   viper.GetString("BINANCE_BASE_URL"),
		EsploraBaseURL:   viper.GetString("ESPLORA_BASE_URL"),
		EtherscanBaseURL: viper.GetString("ETHERSCAN_BASE_URL"),
		EtherscanAPIKey:  viper.GetString("ETHERSCAN_API_KEY"),
	}
	if start := viper.GetString("BINANCE_HISTORY_START"); start != "" {
		parsed, err := time.Parse(time.DateOnly, start)
		if err != nil {
			zap.L().Fatal("BINANCE_HISTORY_START must be a YYYY-MM-DD date", zap.Error(err))
		}
		cfg.BinanceHistoryStart = parsed.UTC()
	}
	if cfg.EtherscanAPIKey == "" {
		zap.L().Warn("ETHERSCAN_API_KEY is empty: the ethereum provider is unavailable")
	}
	return cfg
}

// workerConfig reads the configuration of the workers and the scheduler (defaults when absent)
func workerConfig() worker.Config {
	return worker.Config{
		Workers:       viper.GetInt("SYNC_WORKERS"),
		PollInterval:  viper.GetDuration("SYNC_POLL_INTERVAL"),
		ScheduleEvery: viper.GetDuration("SYNC_SCHEDULER_PERIOD"),
		Interval:      viper.GetDuration("SYNC_INTERVAL"),
		RunTimeout:    viper.GetDuration("SYNC_RUN_TIMEOUT"),
		Overlap:       viper.GetDuration("SYNC_OVERLAP"),
	}
}

// SetupPostgresRepositories initializes the Postgres repositories for the microservice.
func SetupPostgresRepositories() {
	repositories.ReplaceGlobals(repositories.NewPostgres(database.DB().Postgres().DB))
	notifications.ReplaceGlobals(notifications.NewPostgresRepository(database.DB().Postgres().DB))
	settings.ReplaceGlobals(settings.NewPostgresRepository(database.DB().Postgres().DB))
}

// IsHealthy indicates whether the server is healthy.
func IsHealthy() bool {
	return database.DB().Postgres().IsHealthy()
}
