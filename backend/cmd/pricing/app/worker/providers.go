package worker

import (
	"context"
	"errors"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/pricing/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/metrics"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/pricing"
	"go.uber.org/zap"
)

const (
	// outageAlertAfter is how long a provider must be failing before the alert: two daily refreshes in a row
	outageAlertAfter = 20 * time.Hour
	// outagePermission is held by the users notified of an outage (the ones who can read the synchronizations of everyone)
	outagePermission = "admin.sync.read"
)

// Names in pricing_runs of the state of a provider, followed by its price source
const (
	providerOK      = "provider_ok:"      // last refresh with an answer
	providerFailing = "provider_failing:" // first refresh of the current outage
	providerAlerted = "provider_alerted:" // last alert
)

// providerNames are the display names of the providers
var providerNames = map[models.PriceSource]string{models.PriceSourceYahoo: "Yahoo Finance", models.PriceSourceCoinGecko: "CoinGecko"}

// providerHealth counts the outcomes of the requests to a provider during a refresh
type providerHealth struct{ ok, unavailable, failed int }

// down indicates that the provider answered nothing. A single asset without prices may just be delisted.
func (h providerHealth) down() bool {
	return h.ok == 0 && (h.failed > 0 || h.unavailable > 1)
}

type providersHealth map[models.PriceSource]providerHealth

func (p providersHealth) report(source models.PriceSource, err error) {
	h := p[source]
	switch {
	case err == nil:
		h.ok++
	case errors.Is(err, pricing.ErrPriceUnavailable):
		h.unavailable++
	default:
		h.failed++
	}
	p[source] = h
}

// checkProviders records the state of the providers after a refresh and alerts on the lasting outages
func (e *Engine) checkProviders(ctx context.Context, health providersHealth) {
	for source, h := range health {
		var err error
		if h.ok > 0 {
			err = repositories.R().SetLastRun(ctx, providerOK+string(source), e.Now())
		} else if h.down() {
			err = e.providerDown(ctx, source)
		}
		if err != nil {
			zap.L().Error("pricing: record the state of the provider", zap.String("source", string(source)), zap.Error(err))
		}
	}
}

// providerDown notifies the administrators once per outage, when it lasts
func (e *Engine) providerDown(ctx context.Context, source models.PriceSource) error {
	repo, now := repositories.R(), e.Now()
	var last [3]time.Time
	for i, name := range []string{providerOK, providerFailing, providerAlerted} {
		at, err := repo.LastRun(ctx, name+string(source))
		if err != nil {
			return err
		}
		if at != nil {
			last[i] = *at
		}
	}
	ok, since, alerted := last[0], last[1], last[2]
	if since.IsZero() || !since.After(ok) {
		return repo.SetLastRun(ctx, providerFailing+string(source), now)
	}
	if now.Sub(since) < outageAlertAfter || alerted.After(since) {
		return nil
	}
	admins, err := repo.UsersWithPermission(ctx, outagePermission)
	if err != nil {
		return err
	}
	// recorded first: better a lost alert than one per refresh
	if err := repo.SetLastRun(ctx, providerAlerted+string(source), now); err != nil {
		return err
	}
	zap.L().Error("pricing: the provider is down", zap.String("source", string(source)), zap.Time("since", since))
	for _, admin := range admins {
		e.Notify(admin, models.NotificationPriceProviderDown, map[string]any{
			"provider": providerNames[source], "since": since.UTC().Format(pricing.DateLayout),
		})
	}
	return nil
}

// Metrics is the metrics collector of the prices
func (e *Engine) Metrics(ctx context.Context) ([]metrics.Metric, error) {
	repo := repositories.R()
	if repo == nil {
		return nil, errors.New("repository not available")
	}
	ages, err := repo.PriceAges(ctx, e.Now())
	if err != nil {
		return nil, err
	}
	age := metrics.Metric{Name: "fihub_price_age_days", Type: "gauge",
		Help: "Age of the oldest last price among the held assets which have one.", Samples: map[string]float64{}}
	for source, days := range ages {
		age.Samples[metrics.Labels("source", source)] = float64(days)
	}
	success := metrics.Metric{Name: "fihub_price_provider_last_success_timestamp_seconds", Type: "gauge",
		Help: "Time of the last full refresh in which the provider answered.", Samples: map[string]float64{}}
	for source := range providerNames {
		at, err := repo.LastRun(ctx, providerOK+string(source))
		if err != nil {
			return nil, err
		}
		if at != nil {
			success.Samples[metrics.Labels("source", string(source))] = float64(at.Unix())
		}
	}
	return []metrics.Metric{age, success}, nil
}
