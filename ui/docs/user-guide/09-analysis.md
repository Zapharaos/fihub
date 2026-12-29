# 9. Portfolio analysis (`/dashboard/analysis`)

Performance, risk and allocation indicators, with the figures that explain them. At the top: **Analysed accounts** (all or a selection) and the period (1M, 3M, 6M, YTD, 1Y, All).

> These are indicators computed from your data, not investment advice.

## Overview
- KPIs: market value, TWR, XIRR, volatility, max drawdown, Sharpe ratio, cash, idle cash.
- **Concentration**: weight of the largest position, of the top 5, HHI index, effective number of positions.
- **Actual vs target allocation** (bar = actual weight, line = target), with **Edit targets**.
- **Potential duplicates**: pairs of highly correlated positions that add little diversification.

## Positions
Table per asset: **Score** (0 to 100), indicator (**Reinforce?**, **Hold**, **Watch**, **Review**), weight, value, TWR, gap vs benchmark, volatility, max drawdown, Sharpe, beta, trend. Click a score to see its detail.

The score adds up 5 criteria: performance vs benchmark (35 pts), risk-adjusted return (20), concentration (15), trend (15), drop from the high (15). A criterion that can't be computed gets neutral points.

## Risk / return
Bubble chart: volatility on the x-axis, performance (TWR) on the y-axis, size = weight in the portfolio.

## Signals
Alerts ranked by severity (Critical, Warning, Positive, Info): under/outperformance vs benchmark, overweight position, sharp drop, duplicate, possible profit-taking, idle cash, gap from the target allocation, stale price. The **Simulate the sale** button opens the simulator.

**Sale simulator**: choose the account and the quantity (or the whole position), then **Simulate**. Result: sale proceeds, estimated fees, cost basis, gain/loss, estimated tax according to the wrapper (flat tax, PEA under/over 5 years, life insurance under/over 8 years, PER, PEE…), net after tax and new weight. Social charges are counted at 18.6%, or 17.2% for life insurance. An indicative estimate that ignores your personal tax situation and the older rates that may apply to PEA and PEE gains made before 2018.

## Rebalancing
Enter an optional **Extra contribution**, tick or untick **Allow sales**, then **Compute**. Fihub suggests moves (buy/sell, quantity, amount, estimated tax, reason) and shows the gap from the target before/after. Cash and the contribution are used first; sales favour the least-taxed wrapper. Targets must be defined (Settings tab).

## Settings
- **Signal thresholds**: underperformance, maximum weight of a position, drop from the high, outperformance, idle cash, duplicate correlation; **Notify me of critical signals** option.
- **Target allocation**: add targets per dimension (asset class, country, currency, asset). The sum per dimension cannot exceed 100%.
- **Benchmark per asset**: replace an asset's default benchmark.

## Compare (`/dashboard/compare`)
Its own entry in the menu, under Analytics. Two elements side by side: assets, accounts or brokers of your whole portfolio, of the same kind or not (an ETF and an account, for example). **Search an asset I don't own** compares with any asset found on Yahoo Finance or CoinGecko. The selection and the period are kept in the page address, so you can bookmark a comparison.

- **Compared days**: only the days of the period with data for both: held, or with a known price for an asset you don't hold. The page shows the dates used.
- **Performance**: TWR of both since the first shared day. Deposits and withdrawals have no effect, so elements of different sizes compare fairly.
- **Table**: return (TWR, XIRR, gain, income, fees), risk (volatility, max drawdown, Sharpe) and size (value, cost basis, weight). Two assets also show their score, beta and yield on cost; two accounts or brokers their cash share, positions and effective positions. A check marks the better value when one direction is better.
- **Asset you don't hold**: its value and gain are simulated, as if your deposits and withdrawals on the other element had gone into it on the same dates. They are not available if you withdrew more than the simulation was worth. Dividends and fees can't be calculated: its return is that of its price alone, so an asset that pays dividends did better than shown. With two assets you don't hold, only returns, risk and correlation are shown, over 10 years at most (about 1 year for crypto-assets by default).
- **First comparison** with a new asset: its prices are downloaded, which can take a few seconds. The asset joins the shared list of assets, not your portfolio.
- The **i** icons explain the metrics.
- **Correlation**: close to 1, both move together and add little diversification to each other. It needs at least 20 shared days.
- **Assets held in both** (two accounts or brokers): the weight of each shared asset on both sides on the last compared day, and the share of the value invested the same way (the smaller weight of each asset, added up). Two different ETFs on the same index count as different assets.
