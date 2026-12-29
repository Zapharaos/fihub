# 10. Tax (`/dashboard/tax`)

Annual summaries to help you fill in your French tax return. Choose the **Tax year** at the top of the page.

> A calculation aid, not tax advice. Check the amounts and the rules in force before filing.

## Crypto-assets (form 2086)
List of taxable disposals (date, asset, sale price, fees, gain or loss) and values for lines **212** (portfolio value), **213** (sale price), **214** (fees), **220** (net acquisition cost). Crypto-to-crypto swaps, which are not taxable, are listed separately. An "Exempt" mention appears if total disposals stay below the threshold.

## Securities account (form 2074)
Disposals of the year with gains, losses and net result, as well as dividends and interest.

## Wrappers (PEA, life insurance, PER, PEE)
For each wrapper: opening date, **milestone** (5 years for a PEA, 8 years for life insurance) reached or upcoming, contributions and withdrawals, ceiling and remaining amount. A PEE has no milestone: each deposit is locked for its own 5 years.

## Accounts held outside France (forms 3916 and 3916-bis)
French tax residents declare every year the accounts they hold abroad, digital asset accounts included. The list shows the accounts opened, held or closed during the tax year, with what the form asks for: institution, address, website, account number, opening and closing dates, kind of account. **Export (CSV)** gives the list to copy into your declaration.

- **Country**: the one of the account if set, else the one you set on its broker, else the one of the administrator. France means the mainland and the overseas departments. An account without a country is listed but **not exported**: it may be held in France.
- **To complete** lists what is missing and links to where you fill it in: the country, legal name, address and website on the broker (**Edit**), the rest on the account. An administrator can fill in the details of a broker for everyone (Administration > Brokers).
- An **archived** account without a closing date stays in the list every year: unarchive it, set its closing date, and archive it again.
- **Wallets** (type Crypto wallet) are left out: the form covers accounts opened with a third party that holds the assets, not self-custody. Use the type Crypto exchange for a platform.
- Not covered: the use of the account (personal or professional), powers of attorney, the value and payments of a life insurance contract, and the exemption of some online payment accounts. Read the notice of the form on impots.gouv.fr.

## For accurate results
- Give each account the right **type** (CTO, PEA, life insurance…).
- Fill in the **opening date** of your wrappers and foreign accounts, and the **closing date** of closed accounts.
- Read the **Data quality warnings** area: it flags missing or inconsistent data.
- The **Tax** export preset (Transactions > Export) provides a suitable file.
