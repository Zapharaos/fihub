package analysis

import (
	"errors"
	"sort"

	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Kinds of the elements which can be compared
const (
	CompareAsset   = "asset"
	CompareAccount = "account"
	CompareBroker  = "broker"
)

// Errors
var (
	// ErrCompareInvalid: malformed reference, or an element compared with itself
	ErrCompareInvalid = errors.New("compare-invalid")
	// ErrCompareNotFound: the element is not in the portfolio of the user
	ErrCompareNotFound = errors.New("compare-not-found")
)

// CompareSide holds the metrics of one side over the shared window. The amounts Gain, Income and Fees are those of
// the window; the pointers are nil when not computable or not applicable to the kind. An asset without position in the
// period (Held false) is measured on its price alone, dividends and fees excluded: MarketValue and Gain are then those
// of the money of the other side invested in it, nil when the other side is not held either.
type CompareSide struct {
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Symbol      string   `json:"symbol"`
	Held        bool     `json:"held"`
	MarketValue *float64 `json:"market_value"`
	CostBasis   *float64 `json:"cost_basis"`
	Weight      *float64 `json:"weight"`
	TWR         float64  `json:"twr"`
	XIRR        *float64 `json:"xirr"`
	Gain        *float64 `json:"gain"`
	Income      *float64 `json:"income"`
	Fees        *float64 `json:"fees"`
	Volatility  float64  `json:"volatility"`
	MaxDrawdown float64  `json:"max_drawdown"`
	Sharpe      *float64 `json:"sharpe"`
	// Assets only
	Score       *int     `json:"score"`
	Beta        *float64 `json:"beta"`
	YieldOnCost *float64 `json:"yield_on_cost"`
	// Accounts and brokers only
	CashRatio          *float64 `json:"cash_ratio"`
	PositionCount      *int     `json:"position_count"`
	EffectivePositions *float64 `json:"effective_positions"`
}

// ComparePoint is the growth index of both sides at a day (base 100 on the first day)
type ComparePoint struct {
	Date string  `json:"date"`
	A    float64 `json:"a"`
	B    float64 `json:"b"`
}

// SharedHolding is an asset held on both sides on the last day; the weights are shares of the value of each side, cash included
type SharedHolding struct {
	AssetID string  `json:"asset_id"`
	Symbol  string  `json:"symbol"`
	Name    string  `json:"name"`
	ValueA  float64 `json:"value_a"`
	ValueB  float64 `json:"value_b"`
	WeightA float64 `json:"weight_a"`
	WeightB float64 `json:"weight_b"`
}

// CompareReport is the response of GET /analysis/compare. The window is the part of the period during which both
// sides had a value or a price (Shortened: smaller than the period by more than a few days); no such day: no points and only the identity of the sides.
type CompareReport struct {
	Period       string         `json:"period"`
	From         string         `json:"from"`
	To           string         `json:"to"`
	Shortened    bool           `json:"shortened"`
	BaseCurrency string         `json:"base_currency"`
	A            CompareSide    `json:"a"`
	B            CompareSide    `json:"b"`
	Correlation  *float64       `json:"correlation"`
	Points       []ComparePoint `json:"points"`
	// Two accounts or brokers only: Overlap is the share invested the same way (sum of the smaller weights)
	Shared  []SharedHolding `json:"shared"`
	Overlap float64         `json:"overlap"`
}

// Share fills the assets held on both sides, the largest overlap first
func (r *CompareReport) Share(a, b []PositionInput) {
	if r.A.MarketValue == nil || r.B.MarketValue == nil || *r.A.MarketValue <= 0 || *r.B.MarketValue <= 0 {
		return
	}
	values := make(map[uuid.UUID]float64, len(a))
	for _, p := range a {
		values[p.Asset.ID] = p.End.MarketValue
	}
	overlap := 0.0
	for _, p := range b {
		value, ok := values[p.Asset.ID]
		if !ok {
			continue
		}
		h := SharedHolding{AssetID: p.Asset.ID.String(), Symbol: p.Asset.Symbol, Name: p.Asset.Name,
			ValueA: round(value, 2), ValueB: round(p.End.MarketValue, 2),
			WeightA: round(value / *r.A.MarketValue, 6), WeightB: round(p.End.MarketValue / *r.B.MarketValue, 6)}
		overlap += min(h.WeightA, h.WeightB)
		r.Shared = append(r.Shared, h)
	}
	// negative cash can bring the weights above 1
	r.Overlap = round(min(overlap, 1), 6)
	sort.SliceStable(r.Shared, func(i, j int) bool {
		return min(r.Shared[i].WeightA, r.Shared[i].WeightB) > min(r.Shared[j].WeightA, r.Shared[j].WeightB)
	})
}

// setReturns computes the return and risk metrics of a side and returns its cumulative TWR
func (s *CompareSide) setReturns(points []portfolio.Point) []float64 {
	twr, cumulative := portfolio.TWR(points)
	s.TWR = round(twr, 6)
	if x, ok := portfolio.XIRR(portfolio.FlowsForXIRR(points)); ok {
		s.XIRR = ptr(round(x, 6))
	}
	s.Gain = gainOf(points, points[len(points)-1].Value)
	returns := Returns(points)
	s.Volatility = round(Volatility(returns), 6)
	maxDrawdown, _ := Drawdowns(cumulative)
	s.MaxDrawdown = round(maxDrawdown, 6)
	if v := Sharpe(Annualize(twr, len(points)-1), returns); v != nil {
		s.Sharpe = ptr(round(*v, 4))
	}
	return cumulative
}

// gainOf is the gain of the flows of points when they end with a value
func gainOf(points []portfolio.Point, end decimal.Decimal) *float64 {
	gain := end.Sub(points[0].Value)
	for _, p := range points[1:] {
		gain = gain.Sub(p.Flow)
	}
	return ptr(round(gain.InexactFloat64(), 2))
}

// simulate fills the money figures of an asset which is not held: the base value and the flows of the other side
// (own points, nil: not held either) invested in it at its prices. Unknown when the other side withdrew more than
// the simulation was worth.
func (s *CompareSide) simulate(own, prices []portfolio.Point) {
	s.Gain = nil
	if own == nil {
		return
	}
	s.XIRR = nil
	closes := make([]decimal.Decimal, len(prices))
	for i, p := range prices {
		closes[i] = p.Value
	}
	b := portfolio.SimulateBenchmark(own, closes)
	for i := 1; i < len(own); i++ {
		before := b.Values[i-1].Mul(closes[i]).Div(closes[i-1])
		if before.Add(own[i].Flow).LessThan(decimal.New(-1, -2)) {
			return
		}
	}
	end := b.Values[len(b.Values)-1]
	s.MarketValue, s.Gain = ptr(round(end.InexactFloat64(), 2)), gainOf(own, end)
	if b.XIRROK {
		s.XIRR = ptr(round(b.XIRR, 6))
	}
}

// Compare fills the return and risk metrics of both sides, their correlation and the growth indices. a and b are
// the daily points of the sides over the same days (the prices of an asset which is not held).
func (r *CompareReport) Compare(a, b []portfolio.Point) {
	ca, cb := r.A.setReturns(a), r.B.setReturns(b)
	switch {
	case !r.A.Held && !r.B.Held:
		r.A.simulate(nil, a)
		r.B.simulate(nil, b)
	case !r.A.Held:
		r.A.simulate(b, a)
	case !r.B.Held:
		r.B.simulate(a, b)
	}
	if c, ok := Correlation(Returns(a), Returns(b)); ok {
		r.Correlation = ptr(round(c, 4))
	}
	for i := range a {
		r.Points = append(r.Points, ComparePoint{Date: a[i].Date.Format(portfolio.DateLayout),
			A: round(100*(1+ca[i]), 2), B: round(100*(1+cb[i]), 2)})
	}
}
