package analysis

import (
	"testing"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func comparePoints(values, flows []int64) []portfolio.Point {
	out := make([]portfolio.Point, len(values))
	for i := range values {
		out[i] = portfolio.Point{Date: time.Date(2024, 1, i+1, 0, 0, 0, 0, time.UTC), Value: decimal.NewFromInt(values[i]), Flow: decimal.NewFromInt(flows[i])}
	}
	return out
}

func TestCompareSimulation(t *testing.T) {
	prices := comparePoints([]int64{10, 5, 10}, []int64{0, 0, 0})
	// 100 buys 10 units; withdrawing 40 at a price of 5 leaves 2 units, worth 20 on day 3
	r := CompareReport{A: CompareSide{Held: true}}
	r.Compare(comparePoints([]int64{100, 60, 60}, []int64{0, -40, 0}), prices)
	require.NotNil(t, r.B.MarketValue)
	assert.Equal(t, 20.0, *r.B.MarketValue)
	assert.Equal(t, -40.0, *r.B.Gain)
	assert.Equal(t, 0.0, r.B.TWR, "the return is that of the price")
	assert.Equal(t, -0.5, r.B.MaxDrawdown)

	// 80 withdrawn while the simulation is worth 50: no money figures, the return remains
	r = CompareReport{B: CompareSide{Held: true}}
	r.Compare(prices, comparePoints([]int64{100, 20, 20}, []int64{0, -80, 0}))
	assert.Nil(t, r.A.MarketValue)
	assert.Nil(t, r.A.Gain)
	assert.Nil(t, r.A.XIRR)
	assert.Equal(t, -0.5, r.A.MaxDrawdown)
}

func TestShare(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	positions := func(values map[int]float64) (out []PositionInput) {
		for i, v := range values {
			out = append(out, PositionInput{Asset: portfolio.Asset{ID: ids[i]}, End: Amounts{MarketValue: v}})
		}
		return out
	}
	r := CompareReport{A: CompareSide{MarketValue: ptr(1000.0)}, B: CompareSide{MarketValue: ptr(200.0)}}
	r.Share(positions(map[int]float64{0: 100, 1: 600, 2: 300}), positions(map[int]float64{0: 10, 1: 70, 3: 120}))
	require.Len(t, r.Shared, 2)
	assert.Equal(t, ids[1].String(), r.Shared[0].AssetID, "largest overlap first")
	assert.Equal(t, 0.6, r.Shared[0].WeightA)
	assert.Equal(t, 0.35, r.Shared[0].WeightB)
	assert.Equal(t, 0.4, r.Overlap)
}
