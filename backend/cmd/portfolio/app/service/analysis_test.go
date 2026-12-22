package service

import (
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/insights"
	"github.com/Zapharaos/fihub-backend/cmd/portfolio/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/analysis"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
)

var urth = uuid.MustParse("00000000-0000-0000-0000-0000000000b1")

type notified struct {
	userID uuid.UUID
	kind   string
	data   any
}

func setupAnalysis(t *testing.T) (*Service, *insights.Memory, *[]notified) {
	repo, svc, _ := setup(t)
	for n := 1; n <= 10; n++ {
		repo.CloseRows = append(repo.CloseRows, repositories.Close{AssetID: urth, Date: day(n), Close: decimal.NewFromInt(int64(100 + n)), Currency: "EUR"})
	}
	store := insights.NewMemory()
	store.Indices = []portfolio.Asset{{ID: urth, Symbol: analysis.BenchmarkMSCIWorld, Name: "MSCI World", Type: models.AssetETF}}
	var sent []notified
	b := insights.New()
	b.Repository = repositories.R
	b.Store = func() insights.Repository { return store }
	b.Notify = func(userID uuid.UUID, kind string, data any) { sent = append(sent, notified{userID, kind, data}) }
	svc.Insights = b
	return svc, store, &sent
}

func TestGetAnalysisPositionsAndPortfolio(t *testing.T) {
	svc, _, _ := setupAnalysis(t)
	_, err := svc.GetAnalysisPositions(ctx(), &portfoliopb.GetAnalysisPositionsRequest{UserId: user.String(), Period: "2W"})
	assertCode(t, err, codes.InvalidArgument, analysis.ErrPeriodInvalid.Error())
	_, err = svc.GetAnalysisPositions(ctx(), &portfoliopb.GetAnalysisPositionsRequest{UserId: "x"})
	assertCode(t, err, codes.InvalidArgument, ErrUserInvalid.Error())

	res, err := svc.GetAnalysisPositions(ctx(), &portfoliopb.GetAnalysisPositionsRequest{UserId: user.String(), Period: "all"})
	require.NoError(t, err)
	assert.Equal(t, "ALL", res.GetPeriod())
	assert.Equal(t, "2024-01-10", res.GetDate())
	assert.Equal(t, "EUR", res.GetBaseCurrency())
	require.Len(t, res.GetItems(), 2)
	btc, cw8 := res.GetItems()[0], res.GetItems()[1]
	assert.Equal(t, "BTC", btc.GetSymbol())
	assert.InDelta(t, 25000, btc.GetMarketValue(), 1e-6)
	assert.InDelta(t, 0.25, btc.GetTwr(), 1e-6)
	assert.Nil(t, btc.GetBenchmark(), "no bitcoin index seeded in the test")
	assert.Equal(t, "CW8", cw8.GetSymbol())
	assert.InDelta(t, 600, cw8.GetMarketValue(), 1e-6)
	require.NotNil(t, cw8.GetBenchmark())
	assert.Equal(t, urth.String(), cw8.GetBenchmark().GetAssetId())
	assert.NotNil(t, cw8.ExcessReturn)
	assert.Nil(t, cw8.Score, "not enough observations")
	assert.NotEmpty(t, cw8.GetSparkline())

	p, err := svc.GetAnalysisPortfolio(ctx(), &portfoliopb.GetAnalysisPortfolioRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.InDelta(t, 25600, p.GetMarketValue(), 1e-6)
	assert.Len(t, p.GetCorrelations().GetAssetIds(), 2)
	assert.NotEmpty(t, p.GetBreakdowns().GetAccountType())
	assert.InDelta(t, 25000.0/25600, p.GetConcentration().GetTop1Weight(), 1e-4)
}

func TestAnalysisSettingsAndSignals(t *testing.T) {
	svc, store, sent := setupAnalysis(t)
	s, err := svc.GetAnalysisSettings(ctx(), &portfoliopb.GetAnalysisSettingsRequest{UserId: user.String()})
	require.NoError(t, err)
	assert.Equal(t, 0.15, s.GetOverweightThreshold())
	assert.True(t, s.GetNotifyCritical())

	bad := proto.Clone(s).(*portfoliopb.AnalysisSettings)
	bad.DrawdownThreshold = 2
	_, err = svc.UpdateAnalysisSettings(ctx(), &portfoliopb.UpdateAnalysisSettingsRequest{UserId: user.String(), Settings: bad})
	assertCode(t, err, codes.InvalidArgument, analysis.ErrSettingsInvalid.Error())

	s.OverweightThreshold = 0.5
	updated, err := svc.UpdateAnalysisSettings(ctx(), &portfoliopb.UpdateAnalysisSettingsRequest{UserId: user.String(), Settings: s})
	require.NoError(t, err)
	assert.Equal(t, 0.5, updated.GetOverweightThreshold())
	assert.Equal(t, 0.5, store.SettingsMap[user].OverweightThreshold)

	// BTC weighs 98 %: overweight critical, notified once
	all, err := svc.GetAnalysisSignals(ctx(), &portfoliopb.GetAnalysisSignalsRequest{UserId: user.String()})
	require.NoError(t, err)
	require.NotEmpty(t, all.GetItems())
	crit, err := svc.GetAnalysisSignals(ctx(), &portfoliopb.GetAnalysisSignalsRequest{UserId: user.String(), Severities: []string{"critical"}})
	require.NoError(t, err)
	require.Len(t, crit.GetItems(), 1)
	assert.Equal(t, analysis.RuleOverweight, crit.GetItems()[0].GetRule())
	assert.Contains(t, crit.GetItems()[0].GetParamsJson(), `"symbol":"BTC"`)
	require.Len(t, *sent, 1)
	assert.Equal(t, models.NotificationAnalysisCritical, (*sent)[0].kind)

	// the positions carry the rules of their signals
	pos, err := svc.GetAnalysisPositions(ctx(), &portfoliopb.GetAnalysisPositionsRequest{UserId: user.String(), Period: "ALL"})
	require.NoError(t, err)
	assert.Contains(t, pos.GetItems()[0].GetScoreReasons(), analysis.RuleOverweight)

	// evaluated again: nothing new
	svc.Insights.AfterRecompute(ctx(), user)
	assert.Len(t, *sent, 1)

	_, err = svc.GetAnalysisSignals(ctx(), &portfoliopb.GetAnalysisSignalsRequest{UserId: user.String(), Severities: []string{"bad"}})
	assertCode(t, err, codes.InvalidArgument, analysis.ErrSeverityInvalid.Error())
}

func TestAnalysisBenchmarks(t *testing.T) {
	svc, store, _ := setupAnalysis(t)
	res, err := svc.GetAnalysisBenchmarks(ctx(), &portfoliopb.GetAnalysisBenchmarksRequest{UserId: user.String()})
	require.NoError(t, err)
	require.Len(t, res.GetIndices(), 1)
	require.Len(t, res.GetOverrides(), 2)
	for _, o := range res.GetOverrides() {
		assert.True(t, o.GetIsDefault())
		if o.GetAssetId() == etf.String() {
			assert.Equal(t, urth.String(), o.GetBenchmarkAssetId())
		} else {
			assert.Nil(t, o.BenchmarkAssetId)
		}
	}

	id := urth.String()
	set, err := svc.SetAnalysisBenchmark(ctx(), &portfoliopb.SetAnalysisBenchmarkRequest{UserId: user.String(), AssetId: bitcoin.String(), BenchmarkAssetId: &id})
	require.NoError(t, err)
	assert.False(t, set.GetOverride().GetIsDefault())
	assert.Equal(t, urth, store.OverrideMap[user][bitcoin])

	other := uuid.NewString()
	_, err = svc.SetAnalysisBenchmark(ctx(), &portfoliopb.SetAnalysisBenchmarkRequest{UserId: user.String(), AssetId: bitcoin.String(), BenchmarkAssetId: &other})
	assertCode(t, err, codes.InvalidArgument, ErrBenchmarkInvalid.Error())
	_, err = svc.SetAnalysisBenchmark(ctx(), &portfoliopb.SetAnalysisBenchmarkRequest{UserId: user.String(), AssetId: "x"})
	assertCode(t, err, codes.InvalidArgument, models.ErrAssetInvalid.Error())

	set, err = svc.SetAnalysisBenchmark(ctx(), &portfoliopb.SetAnalysisBenchmarkRequest{UserId: user.String(), AssetId: bitcoin.String()})
	require.NoError(t, err)
	assert.True(t, set.GetOverride().GetIsDefault())
	assert.Empty(t, store.OverrideMap[user])
}

func TestCompareAnalysis(t *testing.T) {
	svc, _, _ := setupAnalysis(t)
	compare := func(a, b, period string) (*portfoliopb.CompareAnalysisResponse, error) {
		return svc.CompareAnalysis(ctx(), &portfoliopb.CompareAnalysisRequest{UserId: user.String(), A: a, B: b, Period: period})
	}
	cw8, btc, account := "asset:"+etf.String(), "asset:"+bitcoin.String(), "account:"+cto.String()
	for _, refs := range [][2]string{{cw8, cw8}, {cw8, ""}, {"country:" + etf.String(), btc}, {"asset:x", btc}} {
		_, err := compare(refs[0], refs[1], "ALL")
		assertCode(t, err, codes.InvalidArgument, analysis.ErrCompareInvalid.Error())
	}
	_, err := compare(cw8, "account:"+uuid.NewString(), "ALL")
	assertCode(t, err, codes.InvalidArgument, analysis.ErrCompareNotFound.Error())
	_, err = compare(cw8, "asset:"+uuid.NewString(), "ALL")
	assertCode(t, err, codes.InvalidArgument, analysis.ErrCompareNotFound.Error())
	_, err = compare(cw8, btc, "2W")
	assertCode(t, err, codes.InvalidArgument, analysis.ErrPeriodInvalid.Error())

	// the ETF is held from day 1, bitcoin from day 3: compared from day 3
	r, err := compare(cw8, btc, "ALL")
	require.NoError(t, err)
	assert.Equal(t, "2024-01-03", r.GetFrom())
	assert.Equal(t, "2024-01-10", r.GetTo())
	assert.False(t, r.GetShortened(), "two days are missing: not worth a warning")
	require.Len(t, r.GetPoints(), 8)
	assert.Equal(t, 100.0, r.GetPoints()[0].GetA())
	assert.Equal(t, 100.0, r.GetPoints()[0].GetB())
	assert.InDelta(t, 125, r.GetPoints()[7].GetB(), 1e-6)
	assert.InDelta(t, 0.25, r.GetB().GetTwr(), 1e-6)
	assert.InDelta(t, 5000, r.GetB().GetGain(), 1e-6)
	// 10 × (120 − 100) and the dividend of 5
	assert.InDelta(t, 205, r.GetA().GetGain(), 1e-6)
	assert.InDelta(t, 5, r.GetA().GetIncome(), 1e-6)
	assert.InDelta(t, 600.0/25600, r.GetA().GetWeight(), 1e-6)
	assert.Nil(t, r.Correlation, "not enough observations")
	assert.Nil(t, r.GetA().PositionCount)

	// swapped sides: same figures
	swapped, err := compare(btc, cw8, "ALL")
	require.NoError(t, err)
	assert.True(t, proto.Equal(r.GetA(), swapped.GetB()))

	// an asset and the only account holding it: same return, whole history
	mixed, err := compare(cw8, account, "ALL")
	require.NoError(t, err)
	assert.False(t, mixed.GetShortened())
	assert.Equal(t, "2024-01-01", mixed.GetFrom())
	assert.Equal(t, "CTO", mixed.GetB().GetName())
	assert.InDelta(t, mixed.GetA().GetTwr(), mixed.GetB().GetTwr(), 1e-6)
	assert.InDelta(t, mixed.GetA().GetGain(), mixed.GetB().GetGain(), 1e-6)
	assert.InDelta(t, mixed.GetA().GetIncome(), mixed.GetB().GetIncome(), 1e-6)
	assert.Equal(t, int32(1), mixed.GetB().GetPositionCount())
	assert.Nil(t, mixed.GetB().Beta)
}

func TestCompareAnalysisNotHeld(t *testing.T) {
	repo, svc, _ := setup(t)
	index, doubled, unpriced := uuid.New(), uuid.New(), uuid.New()
	// assets of the shared list, used by another user only
	repo.Data[uuid.New()] = repositories.Inputs{Assets: []portfolio.Asset{{ID: index, Symbol: "IDX", Name: "Index"},
		{ID: doubled, Symbol: "DBL"}, {ID: unpriced, Symbol: "NONE"}}}
	for n := 1; n <= 10; n++ {
		repo.CloseRows = append(repo.CloseRows, repositories.Close{AssetID: index, Date: day(n), Close: decimal.NewFromInt(int64(100 + n)), Currency: "EUR"})
	}
	repo.CloseRows = append(repo.CloseRows, repositories.Close{AssetID: doubled, Date: day(5), Close: decimal.NewFromInt(50), Currency: "EUR"},
		repositories.Close{AssetID: doubled, Date: day(8), Close: decimal.NewFromInt(100), Currency: "EUR"})
	compare := func(a, b string) *portfoliopb.CompareAnalysisResponse {
		r, err := svc.CompareAnalysis(ctx(), &portfoliopb.CompareAnalysisRequest{UserId: user.String(), A: a, B: b, Period: "ALL"})
		require.NoError(t, err)
		return r
	}
	btc, idx := "asset:"+bitcoin.String(), "asset:"+index.String()

	// 20000 invested in the index on day 3 (103), worth 110 on day 10
	r := compare(btc, idx)
	assert.Equal(t, "2024-01-03", r.GetFrom())
	assert.True(t, r.GetA().GetHeld())
	b := r.GetB()
	assert.False(t, b.GetHeld())
	assert.Equal(t, "IDX", b.GetSymbol())
	assert.InDelta(t, 110.0/103-1, b.GetTwr(), 1e-6)
	assert.InDelta(t, 20000*110.0/103, b.GetMarketValue(), 0.01)
	assert.InDelta(t, 20000*110.0/103-20000, b.GetGain(), 0.01)
	assert.NotNil(t, b.Xirr)
	assert.Nil(t, b.Income)
	assert.Nil(t, b.Fees)
	assert.Nil(t, b.CostBasis)
	assert.Nil(t, b.Weight)
	assert.Nil(t, b.Score)

	// the flows of the held side are replayed: 1000 on day 1, dividend of 5 on day 6, sale of 600 on day 9
	r = compare(idx, "account:"+cto.String())
	units := 1000.0/101 - 5.0/106 - 600.0/109
	assert.InDelta(t, units*110, r.GetA().GetMarketValue(), 0.01)
	assert.InDelta(t, units*110-1000+605, r.GetA().GetGain(), 0.01)

	// neither held: prices alone, from the first shared one
	r = compare(idx, "asset:"+doubled.String())
	assert.Equal(t, "2024-01-05", r.GetFrom())
	assert.True(t, r.GetShortened())
	assert.InDelta(t, 1, r.GetB().GetTwr(), 1e-6)
	assert.Nil(t, r.GetA().MarketValue)
	assert.Nil(t, r.GetA().Gain)

	// no price: nothing to compare
	r = compare(btc, "asset:"+unpriced.String())
	assert.Empty(t, r.GetPoints())
	assert.False(t, r.GetB().GetHeld())

	// a user without portfolio can compare two assets
	r, err := svc.CompareAnalysis(ctx(), &portfoliopb.CompareAnalysisRequest{UserId: uuid.NewString(), A: idx, B: "asset:" + doubled.String(), Period: "1M"})
	require.NoError(t, err)
	assert.Len(t, r.GetPoints(), 6)
}

func TestCompareAnalysisSharedHoldings(t *testing.T) {
	repo, svc, engine := setup(t)
	in := repo.Data[user]
	// the wallet also holds 10 units of the ETF
	in.Txs = append(in.Txs, tx(4, wallet, etf, models.BUY, "10", "1000"))
	repo.Data[user] = in
	repo.Mark(user, wallet, day(3))
	require.Equal(t, 1, engine.RunOnce(ctx()))
	compare := func(a, b string) *portfoliopb.CompareAnalysisResponse {
		r, err := svc.CompareAnalysis(ctx(), &portfoliopb.CompareAnalysisRequest{UserId: user.String(), A: a, B: b, Period: "ALL"})
		require.NoError(t, err)
		return r
	}
	r := compare("account:"+cto.String(), "account:"+wallet.String())
	require.Len(t, r.GetShared(), 1, "bitcoin is only in the wallet")
	h := r.GetShared()[0]
	assert.Equal(t, "CW8", h.GetSymbol())
	assert.InDelta(t, 600, h.GetValueA(), 1e-6)
	assert.InDelta(t, 1200, h.GetValueB(), 1e-6)
	assert.InDelta(t, 600/r.GetA().GetMarketValue(), h.GetWeightA(), 1e-6)
	assert.InDelta(t, 1200/r.GetB().GetMarketValue(), h.GetWeightB(), 1e-6)
	assert.InDelta(t, min(h.GetWeightA(), h.GetWeightB()), r.GetOverlap(), 1e-6)

	// an asset is not a set of holdings
	r = compare("asset:"+etf.String(), "account:"+wallet.String())
	assert.Empty(t, r.GetShared())
	assert.Zero(t, r.GetOverlap())
}
