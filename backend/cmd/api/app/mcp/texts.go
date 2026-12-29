package mcp

import (
	"strings"

	"github.com/Zapharaos/fihub-backend/internal/analysis"
	"github.com/Zapharaos/fihub-backend/internal/analysis/rebalance"
	"github.com/Zapharaos/fihub-backend/internal/analysis/simulate"
	"github.com/Zapharaos/fihub-backend/internal/portfolio"
)

// texts explains the codes of the services, which the UI translates (analysis.* in en.json) and an assistant would guess
var texts = map[string]string{
	simulate.NotePFU:             "Securities account: gain subject to the 31.4% flat tax (12.8% income tax + 18.6% social charges).",
	simulate.NoteLossOffset:      "A loss can be offset against gains of the year and of the following 10 years.",
	simulate.NotePEAUnder5Y:      "Withdrawal from a PEA under 5 years: the plan is closed and the gain is subject to the flat tax.",
	simulate.NotePEAOver5Y:       "PEA over 5 years: gain exempt from income tax, only social charges apply.",
	simulate.NoteAVUnder8Y:       "Life insurance under 8 years: gains on withdrawals subject to a 30% flat tax (12.8% income tax + 17.2% social charges).",
	simulate.NoteAVOver8Y:        "Life insurance over 8 years: annual allowance of €4,600 (€9,200 for a couple) on gains.",
	simulate.NotePERLocked:       "PER: savings locked until retirement except for early release cases.",
	simulate.NotePEE:             "PEE: gain exempt from income tax, only social charges apply. Each deposit is locked for 5 years except for early release cases.",
	simulate.NoteCrypto:          "Digital assets: gain taxed at the flat tax when converted into legal tender.",
	simulate.NoteEstimate:        "Estimate based on the lots held and current tax rates.",
	simulate.NoteOpenedAtUnknown: "The opening date of the wrapper is unknown: the tax is estimated with the least favourable rule.",

	simulate.RegimePFU:            "Flat tax (PFU)",
	simulate.RegimePEA:            "PEA (under 5 years)",
	simulate.RegimePEA5Y:          "PEA (5 years or more)",
	simulate.RegimeAssuranceVie:   "Life insurance (under 8 years)",
	simulate.RegimeAssuranceVie8Y: "Life insurance (8 years or more)",
	simulate.RegimePER:            "PER",
	simulate.RegimePEE:            "PEE",
	simulate.RegimeNone:           "Not taxable",

	rebalance.ReasonUnderweight:     "Underweight compared with the target",
	rebalance.ReasonOverweight:      "Overweight compared with the target",
	rebalance.ReasonUseCash:         "Investing the available cash",
	rebalance.ReasonTaxHarvest:      "Selling at a loss (tax optimisation)",
	rebalance.ReasonCheapestWrapper: "Selling in the least taxed account",
	rebalance.ReasonEligibility:     "Asset not eligible for this account",

	signalText(analysis.RuleUnderperformance): "The asset underperforms its index: excess_12m and excess_6m are the gaps over 12 and 6 months.",
	signalText(analysis.RuleOverweight):       "The position weighs more than the threshold set by the user.",
	signalText(analysis.RuleDeepDrawdown):     "The asset fell from its highest price by more than the threshold set by the user.",
	signalText(analysis.RuleDuplicate):        "Two positions move almost identically: they add little diversification.",
	signalText(analysis.RuleOutperformance):   "The asset outperforms its index: excess_12m is the gap over 12 months.",
	signalText(analysis.RuleTrimCandidate):    "Large unrealised gain on a heavy position: taking some profit could be considered.",
	signalText(analysis.RuleIdleCash):         "A large part of the portfolio is uninvested cash.",
	signalText(analysis.RuleTargetDrift):      "The weight of a group drifted from the allocation target of the user.",
	signalText(analysis.RuleStalePrice):       "The last known price is old: the figures of the asset may be wrong.",

	portfolio.WarnRateMissing:  "An exchange rate is missing: the amounts concerned may be wrong",
	portfolio.WarnOversold:     "More units sold or sent than held (quantity held): only those held are counted, purchases are probably missing",
	portfolio.WarnUnpriced:     "Staking reward without a known price: counted as 0, the income is understated",
	portfolio.WarnSplitNoQty:   "Split of an asset that was not held: ignored",
	portfolio.WarnSplitExceeds: "Reverse split that would leave no unit: ignored",
	portfolio.WarnTransferCost: "Incoming transfer without a known price: its cost is counted as 0, the gain may be overstated",

	"analysis.score.relative_performance": "Excess return over the benchmark: -25% gives 0 points, +25% gives 35. Without a benchmark: own return, from -30% to +30%.",
	"analysis.score.risk_adjusted":        "Sharpe ratio: -1 gives 0 points, 1 gives 20. Not computable: 10.",
	"analysis.score.trend":                "Return over the last quarter of the period: -10% gives 0 points, +10% gives 15.",
	"analysis.score.drawdown":             "Distance from the highest price: 15 points at the high, 0 at the drawdown threshold of the user.",
	"analysis.score.concentration":        "Weight of the position: 15 points up to half the overweight threshold, 0 at twice the threshold.",
}

func signalText(rule string) string { return "analysis.signals." + rule + ".title" }

// explain returns the text of a code, or the code itself when it is unknown
func explain(code string) string {
	if text, ok := texts[code]; ok {
		return text
	}
	return code
}

// explainWarning replaces the code of a warning of the tax report ("code: detail (symbol)")
func explainWarning(warning string) string {
	end := strings.IndexAny(warning, ": ")
	if end < 0 {
		return explain(warning)
	}
	return explain(warning[:end]) + warning[end:]
}
