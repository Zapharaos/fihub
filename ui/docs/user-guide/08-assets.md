# 8. Assets

## List (`/dashboard/assets`)

All the assets you hold, across all your accounts: a chart comparing their value or performance (see [Portfolio charts](04-accounts-and-brokers.md#portfolio-charts)), number of assets held, breakdown **By asset** and **by asset class**, and **Breakdown by account**. Search by symbol or name.

Asset types: Crypto, Stock, ETF, Fund, Bond, Cash, Other.

## Asset detail (`/dashboard/assets/:id`)

- **Price source**: Yahoo Finance, CoinGecko, Manual or No price; date of the latest price; **Refresh prices** button.
- **Price history** over the chosen period, adjusted for the [share splits](05-transactions.md#share-splits).
- **Manual prices**: for an asset without market data (euro fund, unlisted asset…), enter its value at a date (date + price). Without a price, Fihub uses the last transaction price.
- **Price coefficient**: an unlisted asset can follow the quote of a listed one, e.g. an employee share fund following the share of the company. When [creating the asset](05-transactions.md), pick the quote under **Follow the price of** and enter the coefficient: value of one unit ÷ price of the share on the same day, both in the same currency. You keep your real number of units and the history is converted into your currency. The value is an estimate: check the coefficient from time to time, and after a split of the share. Only an administrator can change it afterwards; the price history is then recalculated.
- **Custom name**: a readable alias (e.g. "PEA S&P 500") via **Add a custom name / Rename / Remove the name**.
- **Logo**: https URL to a square image (PNG, SVG, WebP).
- **Country** (ISO 3166-1 code, e.g. FR): country of the issuer or domicile of the fund; used for the breakdown by country.
