package insights

import (
	"context"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/analysis"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// marketYears is the history compared over the whole period when neither side is held
const marketYears = 10

// shortenedAfter ignores the few days a full period can miss (CoinGecko serves 365 days up to today, not to the last valuation)
const shortenedAfter = 3 * 24 * time.Hour

// CompareRef identifies an element to compare
type CompareRef struct {
	Kind string
	ID   uuid.UUID
}

// compareSide is a side being built: its accounts (nil for an asset) and the days it had a value
type compareSide struct {
	ref         CompareRef
	accounts    map[uuid.UUID]bool
	metrics     analysis.CompareSide
	first, last time.Time
	// prices are the daily prices (base currency) of an asset which is not held in the period
	prices []portfolio.Point
	// positions of an account or broker on the last compared day
	positions []analysis.PositionInput
}

// newCompareSide resolves a reference: any asset, or an account or broker of the user
func (b *Builder) newCompareSide(ctx context.Context, c Context, ref CompareRef) (*compareSide, error) {
	s := &compareSide{ref: ref, metrics: analysis.CompareSide{Kind: ref.Kind, ID: ref.ID.String()}}
	if ref.Kind == analysis.CompareAsset {
		a, found, err := b.Repository().Asset(ctx, ref.ID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, analysis.ErrCompareNotFound
		}
		s.metrics.Name, s.metrics.Symbol = a.Name, a.Symbol
		return s, nil
	}
	s.accounts = map[uuid.UUID]bool{}
	for _, a := range c.Catalog.Accounts {
		switch {
		case ref.Kind == analysis.CompareAccount && a.ID == ref.ID:
			s.accounts[a.ID], s.metrics.Name = true, a.Name
		case ref.Kind == analysis.CompareBroker && a.BrokerID == ref.ID:
			s.accounts[a.ID], s.metrics.Name = true, a.BrokerName
		}
	}
	if len(s.accounts) == 0 {
		return nil, analysis.ErrCompareNotFound
	}
	return s, nil
}

func (s *compareSide) held(day time.Time) {
	if s.first.IsZero() || day.Before(s.first) {
		s.first = day
	}
	if day.After(s.last) {
		s.last = day
	}
}

// usePrices measures an asset which is not held on its prices from a day to the end of the analysis
func (b *Builder) usePrices(ctx context.Context, c Context, s *compareSide, from time.Time) error {
	var days []time.Time
	for d := from; !d.After(c.End); d = d.AddDate(0, 0, 1) {
		days = append(days, d)
	}
	prices, err := b.prices(ctx, c.Base, map[uuid.UUID]bool{s.ref.ID: true}, days)
	if err != nil {
		return err
	}
	for i, price := range prices[s.ref.ID] {
		if price.IsPositive() {
			s.held(days[i])
			s.prices = append(s.prices, portfolio.Point{Date: days[i], Value: price, Flow: decimal.Zero})
		}
	}
	return nil
}

// Compare compares two elements over the days of the period during which both had a value. An asset without position
// in the period is compared on its prices, whoever holds it.
func (b *Builder) Compare(ctx context.Context, c Context, period string, refA, refB CompareRef) (analysis.CompareReport, error) {
	r := analysis.CompareReport{Period: period, BaseCurrency: c.Base, Points: []analysis.ComparePoint{}, Shared: []analysis.SharedHolding{}}
	if c.Empty {
		c.First = c.End
	}
	start, err := analysis.PeriodBase(period, c.End, c.First)
	if err != nil {
		return r, err
	}
	sideA, err := b.newCompareSide(ctx, c, refA)
	if err != nil {
		return r, err
	}
	sideB, err := b.newCompareSide(ctx, c, refB)
	if err != nil {
		return r, err
	}
	positions, accounts, err := b.snapshots(ctx, c, start)
	if err != nil {
		return r, err
	}
	for _, s := range []*compareSide{sideA, sideB} {
		if s.accounts == nil {
			for _, p := range positions {
				if p.AssetID == s.ref.ID && p.MarketValueBase.IsPositive() {
					s.held(p.Date)
				}
			}
			continue
		}
		for _, a := range accounts {
			if s.accounts[a.AccountID] && a.MarketValue.IsPositive() {
				s.held(a.Date)
			}
		}
	}

	sideA.metrics.Held = sideA.accounts != nil || !sideA.first.IsZero()
	sideB.metrics.Held = sideB.accounts != nil || !sideB.first.IsZero()
	first := c.First
	if !sideA.metrics.Held && !sideB.metrics.Held {
		first = c.End.AddDate(-marketYears, 0, 0)
		if start, err = analysis.PeriodBase(period, c.End, first); err != nil {
			return r, err
		}
	}
	// the base day of a period starting with the portfolio precedes the first snapshot
	if start.Before(first) {
		start = first
	}
	for _, s := range []*compareSide{sideA, sideB} {
		if !s.metrics.Held {
			if err := b.usePrices(ctx, c, s, start); err != nil {
				return r, err
			}
		}
	}

	from, to := sideA.first, sideA.last
	if sideB.first.After(from) {
		from = sideB.first
	}
	if sideB.last.Before(to) {
		to = sideB.last
	}
	r.A, r.B = sideA.metrics, sideB.metrics
	if sideA.first.IsZero() || sideB.first.IsZero() || from.After(to) {
		return r, nil
	}
	r.From, r.To = from.Format(portfolio.DateLayout), to.Format(portfolio.DateLayout)
	r.Shortened = from.Sub(start) > shortenedAfter || c.End.Sub(to) > shortenedAfter

	c.End = to
	whole, err := b.build(ctx, c, from, positions, accounts)
	if err != nil {
		return r, err
	}
	total := 0.0
	if n := len(whole.Points); n > 0 {
		total = f64(whole.Points[n-1].Value)
	}
	scored := analysis.ComputePositions(whole, c.Settings)
	pointsA, err := b.comparePoints(ctx, c, from, sideA, whole, scored, positions, accounts)
	if err != nil {
		return r, err
	}
	pointsB, err := b.comparePoints(ctx, c, from, sideB, whole, scored, positions, accounts)
	if err != nil {
		return r, err
	}
	for _, s := range []*compareSide{sideA, sideB} {
		if s.metrics.Held && total > 0 {
			weight := *s.metrics.MarketValue / total
			s.metrics.Weight = &weight
		}
	}
	r.A, r.B = sideA.metrics, sideB.metrics
	r.Compare(pointsA, pointsB)
	r.Share(sideA.positions, sideB.positions)
	return r, nil
}

// comparePoints fills the amounts and the metrics specific to the kind of a side, and returns its daily points
func (b *Builder) comparePoints(ctx context.Context, c Context, from time.Time, s *compareSide, whole analysis.PortfolioInput,
	scored []analysis.PositionMetrics, positions []portfolio.PositionSnapshot, accounts []portfolio.AccountSnapshot) ([]portfolio.Point, error) {
	m := &s.metrics
	if !m.Held {
		// one price per day, without gap after the first one
		skip := int(from.Sub(s.first).Hours() / 24)
		return s.prices[skip : skip+int(c.End.Sub(from).Hours()/24)+1], nil
	}
	if s.accounts == nil {
		for _, p := range scored {
			if p.AssetID == m.ID {
				m.MarketValue, m.CostBasis = &p.MarketValue, &p.CostBasis
				m.Score, m.Beta, m.YieldOnCost = p.Score, p.Beta, p.YieldOnCost
			}
		}
		for _, p := range whole.Positions {
			if p.Asset.ID == s.ref.ID {
				income, fees := p.End.Income-p.Start.Income, p.End.Fees-p.Start.Fees
				m.Income, m.Fees = &income, &fees
				return p.Points, nil
			}
		}
		// unreachable: the asset has a value on the last day
		return nil, analysis.ErrCompareNotFound
	}

	var cost, income, fees float64
	var ownPositions []portfolio.PositionSnapshot
	for _, p := range positions {
		if s.accounts[p.AccountID] {
			ownPositions = append(ownPositions, p)
		}
	}
	var ownAccounts []portfolio.AccountSnapshot
	for _, a := range accounts {
		if !s.accounts[a.AccountID] {
			continue
		}
		ownAccounts = append(ownAccounts, a)
		if a.Date.Equal(c.End) {
			cost += f64(a.CostBasis)
		}
		// the amounts of an account snapshot are those of its day; the base day is excluded like its flows
		if a.Date.After(from) && !a.Date.After(c.End) {
			income += f64(a.Income)
			fees += f64(a.Fees)
		}
	}
	in, err := b.build(ctx, c, from, ownPositions, ownAccounts)
	if err != nil {
		return nil, err
	}
	s.positions = in.Positions
	report, count := analysis.ComputePortfolio(in, c.Settings), len(in.Positions)
	m.CostBasis, m.Income, m.Fees = &cost, &income, &fees
	m.MarketValue, m.CashRatio, m.PositionCount = &report.MarketValue, &report.IdleCashRatio, &count
	if count > 0 {
		m.EffectivePositions = &report.Concentration.EffectivePositions
	}
	return in.Points, nil
}

// snapshots loads the snapshots of the analysed accounts from a day to the end of the analysis
func (b *Builder) snapshots(ctx context.Context, c Context, from time.Time) ([]portfolio.PositionSnapshot, []portfolio.AccountSnapshot, error) {
	repo := b.Repository()
	filter := repositories.SnapshotFilter{UserID: c.UserID, AccountIDs: c.Accounts, From: from, To: c.End}
	positions, err := repo.PositionSnapshots(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	accounts, err := repo.AccountSnapshots(ctx, filter)
	return positions, accounts, err
}
