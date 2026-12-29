# 3. Dashboard (`/dashboard`)

The dashboard shows your wealth at market value, in your analysis currency.

## Without transactions

As long as no transaction exists, a "No transactions yet" screen offers shortcuts: add a transaction, see transactions, manage brokers, manage accounts.

## Computation status

The daily portfolio history is computed on the server. An indicator shows **Computing…**, **Up to date as of …** or **Not computed yet**. The **Recompute** button restarts the computation (useful after a large import).

## Sections

- **Net worth**: your accounts plus your properties, minus your loans. Shown once you have added a [property or a loan](04c-property-and-loans.md), and hidden while the filters leave something out.
- **Key indicators**: market value (including cash), unrealized gain (and cost basis), income and fees, performance (TWR).
- **Value over time**: value chart, with **Group by** (asset class, account, broker, country, currency, asset). **Net worth** shows the accounts, the property and the loans together.
- **Performance**: TWR, annualized return (XIRR), gain, net contributions. The **Compare with…** field adds a benchmark index or asset (e.g. CW8, BTC).
- **Allocation**: donut at market value, groupable by asset class, account, broker, country, currency or asset.
- **Top & flop of the period**.
- **Dividends & interest (12 months)**: dividends, interest, staking.
- **Open positions**: quantity, average cost, price, value, unrealized gain, weight, fees. A note flags assets without a market price (the last transaction price is used instead).
- **Recent transactions** with a **View all** link (transactions of a same day ordered by creation date).

The **Filters** button, next to the period, excludes accounts, brokers or assets from every section of the dashboard for the current visit only.
- **Bank cash flow**: income, expenses and net of your bank accounts over 12 months. The detail by category is on the [Cash flow](04b-bank-connections.md) page.

## Understanding TWR and XIRR

- **TWR** (time-weighted return): the performance of your investments alone, without the effect of your deposits and withdrawals. Ideal for comparing with an index.
- **XIRR** (annualized return): your personal return per year, which takes into account the timing and amount of each contribution.
