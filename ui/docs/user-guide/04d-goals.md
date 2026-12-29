# 4d. Goals (`/dashboard/goals`)

Set an amount to reach by a date, see where you stand, how much to save each month, and a projection.

## Add a goal

- **Target amount and date**: the amount is in today's money. The date is at most 60 years away.
- **Monthly saving**: leave it empty to use the average of your deposits minus your withdrawals over the last complete months (12 at most). The month of your first data is left out, because it holds what you already had. A large one-off transfer, or an account added later with its balance, raises this average: enter your own amount if it looks wrong.
- **Expected yearly return**: 4% by default. It is an assumption for you to choose. Fihub never derives it from your past performance, which would be misleading over a short history.
- **Yearly inflation**: 2% by default. It is removed from the return.
- **Accounts**: all of them, including the ones you add later, or only those you choose. If every chosen account is deleted, the goal counts nothing until you choose others.

## Read a goal

- **Monthly saving needed**: what reaches the target on time in the central scenario.
- **Status**: **Reached** (the current value is at least the target), **On track** (your monthly saving is enough in the central scenario), **Behind** (it is not), **Date passed** (the target was not reached in time).
- **Three scenarios**: **Central** uses the return you entered, **Cautious** 2 points less and **Optimistic** 2 points more. The dashed line is the target.

These are assumptions, not a forecast nor investment advice: markets do not rise steadily, and the value can end up below the cautious scenario.

## Good to know

- Amounts are in today's money, and the monthly saving is supposed to follow the inflation: €500 a month means a little more each year.
- [Property and loans](04c-property-and-loans.md) are left out: a goal only counts your accounts.
- Taxes and future fees are not deducted.
- A goal in another currency is converted at the last known rate.
- Goals are part of the backup of **Profile > Data**. When you restore it, the ones you already have (same name and same date) are kept as they are.
