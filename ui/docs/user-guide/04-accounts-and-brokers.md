# 4. Accounts and brokers

## Concepts

- A **broker** (or provider) is the institution: bank, broker, crypto exchange…
- An **account** is a specific wrapper at that provider (PEA, CTO, savings account, wallet…). **Every transaction belongs to an account.**

## Accounts page (`/dashboard/accounts`)

Header: total value, number of accounts shown, synchronized accounts (and those in error), link to the sync history. A chart compares the value or performance of the accounts (see [Portfolio charts](#portfolio-charts)), and charts show the breakdown **By account** and **by account type**. Accounts are grouped (Investment wrappers, Savings, Crypto, Bank, Other) and can be filtered with "Search an account or a broker".

Columns: name, type, currency, number of transactions, sync status, value, unrealized gain/loss.

### Create an account

Click **Add an account**, then fill in:

| Field | Tip |
|---|---|
| Provider | Required. |
| Account name | 1 to 100 characters, unique among your accounts. |
| Account type | Bank account, Broker, Crypto exchange, Crypto wallet, PEA, PEA-PME, Securities account (CTO), Life insurance, PER, PEE, Savings account, Other. **The type determines the tax treatment.** |
| Reference currency | e.g. EUR. |
| Account number (optional) | IBAN, account number or wallet address. For an account linked to a bank, the IBAN given by the bank, which you can correct. The form 3916 asks for the full number. |
| Opening date (optional) | Used for tax milestones (5 years for a PEA, 8 years for life insurance). **Fill it in.** |
| Closing date (optional) | Used for the yearly list of accounts held outside France (see [Tax](10-taxes.md)). Set it before you archive the account. |
| Country (optional) | Two-letter code, only if it is not the country of the provider (e.g. a French IBAN at a foreign bank). |
| Track cash | On: deposits and withdrawals are the money flows and the cash balance is tracked. Off: every buy/sell is treated as a contribution/withdrawal. |
| Archived account | Closes the account: hidden by default and read-only. |

### Account actions (row menu)

- **Edit**, **Import a file**, **Transactions** (list filtered on this account), **Synchronization** settings.
- **Archive / Unarchive**: archiving closes the account. It is hidden by default but keeps its history: its transactions still count in your totals and charts. An archived account is **read-only**: no edit, import, synchronization nor transaction change until you unarchive it. **Show archived (n)** lets you see them again; on a broker page, archived accounts are marked and hidden unless you turn on the same switch.
- **Delete**: if the account contains transactions, a second confirmation ("Delete everything") warns that they will be **permanently deleted**. Prefer archiving if in doubt.

### API keys

In the account menu > **Synchronization**, shown when the chosen source needs them (Binance): key, secret and passphrase (only if the platform requires one). They are encrypted and never shown again; you can **Replace** or **Delete** them. **Only use read-only keys**, never keys with withdrawal or trading rights.

### Account detail (`/dashboard/accounts/:id`)

Indicators (net invested, income, fees, TWR performance), the [portfolio chart](#portfolio-charts) (split by asset; on a broker, also by account) and the **Positions** (not shown for savings and bank accounts, which only hold cash), **Recent transactions** and **Synchronization** tabs (provider, automatic or manual mode, last run, last success). Recent transactions of a same day are ordered by their creation date. The open tab is kept when you come back from a transaction.

### Portfolio charts

The account, broker, accounts, brokers and assets pages share one chart:

- In the bar: the measure (**Value** or **Performance %**) and the usual periods (1M, YTD, 1Y, All).
- **Options** opens a side panel with every period (custom range included), **Split by** (total, account, broker or asset, depending on the page), the chart type (**Line** or **Area**; split by element, the area view stacks them), the granularity and the **filters**.
- **Value**: value, net invested and gain (value minus net invested). Hover the chart to read the figures of a day.
- **Performance %**: TWR, XIRR, gain and net contributions for the total; split by element, the gain over the amount invested in each element.
- **Filters** exclude accounts, brokers or assets from the chart only: nothing is hidden elsewhere and they are reset when you leave the page. An excluded asset is taken out of the value; its purchases count as withdrawals and its sales and income as deposits, so the net invested and the TWR are those of the rest of the portfolio. Excluding an account or a broker removes it entirely.

The chart does not change the tables below it (positions, recent transactions, accounts).

## Brokers page (`/dashboard/brokers`)

List of the brokers you use with their number of accounts, a chart comparing them (see [Portfolio charts](#portfolio-charts)), plus **Breakdown by broker** and **Unrealized gains by broker** charts.

### Add a broker (`/dashboard/brokers/add`)

1. **Select a broker** from the list managed by the administrator.
2. **Add broker**.

Automatic synchronization is then set up account by account, from each account's **Synchronization** settings.

The broker detail (`/dashboard/brokers/:id`) shows the same consolidated view as the account detail, with an **Accounts** tab. **Edit** (here or in the row menu of the list) sets the legal name, address, country and website of the broker for you only: they are used to declare your foreign accounts (see [Tax](10-taxes.md)) and win over the ones of the administrator. They apply to all your accounts at this broker. Removing a broker **deletes all associated transactions** (irreversible).
