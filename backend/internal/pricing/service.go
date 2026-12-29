package pricing

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

// maxCarryDays is the margin requested before the first missing day, so that it can carry a previous close
const maxCarryDays = 10

type onFetchKey struct{}

// OnFetch returns a context reporting the outcome of every request made by Closes to a provider: Closes itself
// falls back on the cached closes and hides the failures.
func OnFetch(ctx context.Context, report func(source models.PriceSource, err error)) context.Context {
	return context.WithValue(ctx, onFetchKey{}, report)
}

type service struct {
	repository Repository
	providers  map[models.PriceSource]PriceProvider
	// now returns the current time (replaced in tests)
	now func() time.Time
}

// NewService builds a Service from its collaborators (providers keyed by their price source)
func NewService(repository Repository, providers map[models.PriceSource]PriceProvider) Service {
	return NewServiceWithClock(repository, providers, time.Now)
}

// NewServiceWithClock builds a Service with a clock (tests)
func NewServiceWithClock(repository Repository, providers map[models.PriceSource]PriceProvider, now func() time.Time) Service {
	if providers == nil {
		providers = map[models.PriceSource]PriceProvider{}
	}
	return &service{repository: repository, providers: providers, now: now}
}

// Closes implements Service
func (s *service) Closes(ctx context.Context, asset Asset, start, end time.Time) (map[string]decimal.Decimal, error) {
	result := map[string]decimal.Decimal{}
	start, end = Day(start), Day(end)
	if today := Day(s.now()); end.After(today) {
		end = today
	}
	if start.After(end) || asset.PriceSource == models.PriceSourceNone || asset.PriceSource == "" {
		return result, nil
	}

	cached, err := s.repository.GetRange(ctx, asset.ID, start, end)
	if err != nil {
		return nil, err
	}

	// Provider sources: fetch the days which are not cached yet
	if asset.PriceSource.IsProvider() {
		var missing []time.Time
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if _, ok := cached[d.Format(DateLayout)]; !ok {
				missing = append(missing, d)
			}
		}
		if len(missing) > 0 {
			err := s.fetch(ctx, asset, missing[0], missing[len(missing)-1], cached)
			if report, ok := ctx.Value(onFetchKey{}).(func(models.PriceSource, error)); ok {
				report(asset.PriceSource, err)
			}
			if err != nil {
				zap.L().Warn("pricing: cannot fetch the closes", zap.String("asset_id", asset.ID.String()),
					zap.String("source", string(asset.PriceSource)), zap.Error(err))
				if len(cached) == 0 {
					return result, nil
				}
			}
		}
	}

	// Resolve each day: its own close or the last known before it
	current, found, err := s.repository.LastBefore(ctx, asset.ID, start)
	if err != nil {
		return nil, err
	}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		key := d.Format(DateLayout)
		if value, ok := cached[key]; ok {
			current, found = value, true
		}
		if found {
			result[key] = current
		}
	}
	return result, nil
}

// fetch requests the closes of [first, last] from the provider of the asset, expands them to every calendar day
// (up to the last publication) and caches them. The current day is not cached (its close is not final).
func (s *service) fetch(ctx context.Context, asset Asset, first, last time.Time, cached map[string]decimal.Decimal) error {
	provider, ok := s.providers[asset.PriceSource]
	if !ok || provider == nil {
		return ErrProviderUnavailable
	}
	var published map[string]decimal.Decimal
	var err error
	start := first.AddDate(0, 0, -maxCarryDays)
	if splitProvider, ok := provider.(SplitProvider); ok {
		var splits []Split
		published, splits, err = splitProvider.RangeWithSplits(ctx, asset.SourceID(), start, last)
		if err == nil && len(published) > 0 {
			// On failure nothing is cached: closes adjusted differently must not be mixed. The next fetch retries.
			err = s.syncSplits(ctx, splitProvider, asset, splits, cached)
		}
	} else {
		published, err = provider.Range(ctx, asset.SourceID(), asset.Currency(), start, last)
	}
	if err != nil {
		return err
	}
	published = applyCoefficient(asset, published)
	today := Day(s.now())

	var toStore []Price
	eachDay(published, func(d time.Time, value decimal.Decimal) {
		key := d.Format(DateLayout)
		// Earlier days only served the carry over
		if _, ok := cached[key]; ok || d.Before(first) {
			return
		}
		cached[key] = value
		if d.Before(today) {
			toStore = append(toStore, Price{AssetID: asset.ID, Date: d, Close: value, Currency: asset.Currency(), Source: asset.PriceSource})
		}
	})
	if err := s.repository.Insert(ctx, toStore); err != nil {
		zap.L().Warn("pricing: cannot cache the closes", zap.String("asset_id", asset.ID.String()), zap.Error(err))
	}
	return nil
}

// applyCoefficient converts the closes of the quoted security into closes of the asset, rounded as they are stored
func applyCoefficient(asset Asset, closes map[string]decimal.Decimal) map[string]decimal.Decimal {
	coefficient := asset.Coefficient()
	if coefficient.Equal(decimal.NewFromInt(1)) {
		return closes
	}
	result := make(map[string]decimal.Decimal, len(closes))
	for day, value := range closes {
		result[day] = value.Mul(coefficient).Round(10)
	}
	return result
}

// eachDay calls f for every calendar day of the published closes, the days without close carrying the last one
func eachDay(published map[string]decimal.Decimal, f func(d time.Time, value decimal.Decimal)) {
	if len(published) == 0 {
		return
	}
	keys := make([]string, 0, len(published))
	for k := range published {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	startDay, _ := time.Parse(DateLayout, keys[0])
	endDay, _ := time.Parse(DateLayout, keys[len(keys)-1])
	var current decimal.Decimal
	for d := startDay; !d.After(endDay); d = d.AddDate(0, 0, 1) {
		if value, ok := published[d.Format(DateLayout)]; ok {
			current = value
		}
		f(d, current)
	}
}

// syncSplits stores the splits which are not known yet. The closes cached before a new split are not adjusted for it:
// the whole cached history is then fetched again and replaced (in the database and in cached).
func (s *service) syncSplits(ctx context.Context, provider SplitProvider, asset Asset, splits []Split, cached map[string]decimal.Decimal) error {
	state, err := s.repository.Splits(ctx, asset.ID)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, split := range state.Splits {
		known[split.Date.Format(DateLayout)] = true
	}
	isNew := func(split Split) bool { return !known[split.Date.Format(DateLayout)] }
	if state.Synced && !slices.ContainsFunc(splits, isNew) {
		return nil
	}
	closes := map[string]decimal.Decimal{}
	if state.FirstClose != nil {
		published, history, err := provider.RangeWithSplits(ctx, asset.SourceID(), state.FirstClose.AddDate(0, 0, -maxCarryDays), Day(s.now()))
		if err != nil {
			return err
		}
		published = applyCoefficient(asset, published)
		eachDay(published, func(d time.Time, value decimal.Decimal) { closes[d.Format(DateLayout)] = value })
		splits = append(history, splits...)
	}
	if err := s.repository.SaveSplits(ctx, asset.ID, asset.PriceSource, splits, closes); err != nil {
		return err
	}
	for key := range cached {
		if value, ok := closes[key]; ok {
			cached[key] = value
		}
	}
	return nil
}

// Search implements Service: the candidates of every provider (in a stable order: yahoo, then coingecko).
// A failing provider is skipped; the error is only returned when every provider failed.
func (s *service) Search(ctx context.Context, query string) ([]Candidate, error) {
	query = strings.TrimSpace(query)
	result := []Candidate{}
	if query == "" {
		return result, nil
	}
	var lastErr error
	failed := 0
	for _, source := range []models.PriceSource{models.PriceSourceYahoo, models.PriceSourceCoinGecko} {
		provider, ok := s.providers[source]
		if !ok || provider == nil {
			continue
		}
		candidates, err := provider.Search(ctx, query)
		if err != nil {
			zap.L().Warn("pricing: search failed", zap.String("source", string(source)), zap.Error(err))
			lastErr = err
			failed++
			continue
		}
		result = append(result, candidates...)
	}
	if failed > 0 && failed == len(s.providers) {
		return nil, lastErr
	}
	return result, nil
}
