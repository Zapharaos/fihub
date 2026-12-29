# 4c. Property and loans (`/dashboard/property`)

Add your real estate and your loans to see your **net worth** on the [dashboard](03-dashboard.md): the value of your accounts, plus your properties, minus what is left to repay.

Property and loans only count in the net worth. The market value, the performance (TWR, XIRR), the analysis, the allocation, the recaps and the tax report leave them out.

## Property

- **Purchase date and price**: the property counts from that day, at that price.
- **Purchase fees** (notary, agency): for information, not part of the value.
- **Estimates**: when the value changes, add an estimate with its date. It applies until the next one; the value does not move in between.
- **Your share**: enter the whole amounts, and 50 if you own half. Only your share is counted.
- **Sale date**: the property is worth nothing from that day, and the history is kept. Deleting the property removes it from the past too.

## Loans

- Enter the amount borrowed, the yearly rate without the insurance, the start date and the duration in months. The first payment is one month after the start date.
- **Monthly payment**: computed when left empty. Fill it in if your bank's differs, for example after rounding. A payment equal to the interest means that the whole capital is repaid at the end (interest-only loan).
- **Insurance**: for information, not part of the debt.
- **Property financed**: optional. The loan is then deducted from the net value of that property, and takes its share when you create it.
- **Early repayment date (in full)**: nothing is owed from that day.
- **Changes**: a partial early repayment, a renegotiated rate or a new monthly payment, each with its date. The history before that date does not change. Without a new payment, choose what stays the same: the end date (the payment is recomputed) or the payment (the loan ends sooner, or later if the rate rises). An interest-only loan stays so, with its end date.

A change made between two payments counts for the whole month: the balance can differ from your bank's by a few days of interest. Early repayment penalties are not part of the debt.

The payments themselves are not deduced from your accounts: they come from your bank transactions, and rents and charges are followed on the [Cash flow](/dashboard/cash-flow) page.

> **Do not count a loan twice.** Some banks send the loan as an account with a negative balance through the [bank connections](04b-bank-connections.md). If it is already one of your accounts, do not add it here, or remove that account.

## Good to know

- Amounts in another currency are converted at the rate of each day. Before the first rate known, that first rate is used.
- Property and loans are part of the backup of **Profile > Data**. When you restore it, the ones you already have (same name and same date) are kept as they are.
