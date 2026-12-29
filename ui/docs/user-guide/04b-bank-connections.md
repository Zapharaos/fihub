# 4a. Bank connections (Enable Banking)

Fihub can automatically import the accounts and transactions of your bank through [Enable Banking](https://enablebanking.com), an aggregator licensed under the European PSD2 directive. This chapter covers the whole process, from creating your application to renewing the consent.

## 1. What "BYOK" means

BYOK stands for *Bring Your Own Key*. Fihub has no contract with Enable Banking on your behalf: **you** create an Enable Banking application and give Fihub its application ID and private key. You stay in control of the access and can revoke it at any time, in Fihub or at Enable Banking.

## 2. Create an Enable Banking account and application

1. Sign up to the [Enable Banking Control Panel](https://enablebanking.com/cp/applications).
2. Click **Register new application** and pick the environment:
   - **Sandbox**: mock banks, ideal to test safely;
   - **Production**: your real banks (the application must be activated by Enable Banking, usually by linking your own accounts).
3. Let Enable Banking **generate the key pair** in the browser, then **download the private key .pem file**. Keep it safe: it cannot be downloaded again.
4. In **Allowed redirect URLs**, register exactly the redirect URL shown (with a copy button) in [Profile → Banks](/profile/bank). It looks like `<Fihub API address>/api/v1/bank/callback`.
5. Confirm, then note the **application ID** (a UUID) shown on the application page.

## 3. Enter the credentials in Fihub (`/profile/bank`)

Open [Profile → Banks](/profile/bank), enter the application ID, upload the `.pem` file (it is read in your browser and only sent to Fihub), choose *Sandbox* or *Production* to match your application, then click **Save**. Fihub checks the credentials with Enable Banking right away.

## 4. Connect a bank

1. Click **Add a bank**.
2. Choose the country, then search your bank in the list.
3. You are redirected to your bank to sign in and grant read access.
4. Back on the **Accounts** page, a message confirms the connection; the accounts and their transactions are imported.

### Which accounts are covered?

Enable Banking relies on the European PSD2 directive, which only requires banks to open **payment accounts** (current accounts).

- **Savings accounts (Livret A, LEP, LDDS…)**: imported only if your bank chooses to expose them. On the bank's consent screen, check that they are offered and selected.
- **Securities accounts (PEA, CTO) and life insurance**: outside PSD2, they cannot be connected. Use the [file import](/help/imports) or a broker sync instead.

## 5. Automatic synchronization

Active connections are synchronized automatically in the background (every 6 hours by default). Duplicates are detected and skipped. You can also start a synchronization right away with the **Sync** button.

Accounts imported from a bank are synchronized **through their bank connection**, not through the "Sync settings" (API keys, addresses) of other accounts. On these accounts, from the **Accounts** list (⋮ menu or ⟳ button) or from the header of the account detail page:

- **Sync now** starts an immediate synchronization of the connection (all the accounts of that bank);
- **Bank connection** shows the bank, the connection status, the consent expiry date and the last synchronization, with a **Manage connection** link to `/profile/bank` (renewal, deletion).

Every synchronization (manual, automatic, or the initial one right after connecting) is listed in the **Synchronization history** of each linked account: **Sync** tab of the account page, **Synchronization history** link of the "Bank connection" dialog, or the **Sync history** page (provider "Enable Banking"). It shows the date, duration, status, imported and duplicate counts, and the error if any.

## 5a. Automatic classification of the transactions

At each synchronization, Fihub classifies the imported bank transactions:

- **Interest** (`INTEREST`): ISO 20022 bank transaction code of the interest family (`…-INTR`) or a label containing "intérêts", "interets", "interest" or "rémunération". Debit interest is classified as a fee.
- **Fees** (`FEE`): code `CHRG`, `FEES` or `COMM`, or a label containing "frais", "commission", "cotisation", "agios" or "fee".
- **Internal transfers** (`TRANSFER_OUT` / `TRANSFER_IN`): a debit and a credit of the same amount and currency between two of your accounts, at most 3 days apart (or whose counterparty IBAN is one of your accounts). Both legs are linked: the transaction page offers "Open the other leg of the transfer". They count neither as income nor as expenses.
- Otherwise **Deposit** (`DEPOSIT`, money in) or **Withdrawal** (`WITHDRAWAL`, money out).

The page of a bank transaction also shows the counterparty, its IBAN, the bank transaction code, the merchant category code (MCC) and the raw remittance information; the notes stay a readable label.

**Fix the type**: edit the transaction ("Edit" or "Change the type") and pick another type. The type becomes "Type edited" and is never recomputed by the synchronization again; automatically classified transactions show "Auto-classified".

**Dashboard**: the "Bank cash flow" card of the overview shows, over 12 months, the monthly income, expenses and net of your bank accounts, converted into your analysis currency. Internal transfers are excluded, interest counts as income (and also appears in "Dividends & interest"), fees as expenses. Without a bank account, the card offers to connect a bank.

## 5b. Income and spending

The [Cash flow](/dashboard/cash-flow) page lists the months of a year, or the last 12 months: income, spending, what you saved (income minus spending) and invested. The Status column tells what is left to do: the month in progress, the payments to categorize, the months you checked, and those which changed since. Above, a chart puts the income and the spending of each month side by side, and another one shares the spending of the year between the categories. The Analysis tab is described below. Your categories, budgets and rules are behind the "Categories and rules" button.

**The detail of a month**: click a month to open it, or the Total for the whole year (or the last 12 months). The arrows go to the period before or after. Three tabs hold the detail: Summary (income and spending per category), Transactions (every payment, with the payees and payments that cost the most) and Comparison. The Summary lists the income, then the spending, each with its total and its categories; the spending also shows the budgets. In the Transactions, money in is green with a "+", and All / Spending / Income picks what is listed. For a month, the Summary also shows how the spending is shared between the categories, and how it adds up day by day next to the month before. For a year, its chart shows the categories month by month, stacked or as lines. Your seven biggest categories of the year have their own color and the smaller ones are added up in "Others": hover it in the legend to see their names. Click a category in the legend to hide it (e.g. the rent, to see the others better) and again to show it, or tick the categories to show in the list above the chart: both always match, and the table is not affected. Click a category in the table to list its payments; it is then alone in the chart, until you click "Show all". Amounts are converted into your analysis currency.

**Comparing**: the figures of the Summary show the change from the previous month and from the same month last year (from the previous year, for a year). The Comparison tab lists the categories that changed, the income then the spending, the biggest change first. Pick there what to compare with. For a month: your average over 12 months (the 12 before it, or fewer when your history is shorter), the previous month, the same month last year or any other month. For a year: any other year; a year in progress is compared with the same months. 

**Checking a month**: once you have gone through a month, click "Mark as checked" at the top. The list then shows it as checked; the cross next to the date removes the check. If a payment of a checked month is later added, removed, modified or moved to another category (by a synchronization or a new rule, for example), the page tells you that the month changed since.

**Estimated end of the month**, in the Summary of the current month: what is already spent, plus the recurring payments still to come, plus your usual spending for the days left (the average of up to 6 past months, without the recurring payments). It also tells which budgets should be exceeded, and around which day. It is an estimate: an exceptional expense cannot be foreseen.

**Analysis**: this tab of the list looks at your payments as a whole, whatever the displayed year.

- **Recurring payments**: subscriptions, rent, insurance... paid every week, every 2 weeks, or every 1, 2, 3, 6 or 12 months, with the next date, a change of price, and those which are new, late or seem stopped. They are recognized by the payee, the dates and the amounts: a weekly payment needs 4 of them (of the same amount), a monthly one 3, a yearly one 2, so a short history finds less. Click the frequency to pick another one when it is wrong. Remove a wrong payment with the cross (it moves to "Not recurring", where you can bring it back), and pick a missing payee in the list. The choice applies to every payment of this payee.
- **Budgets over the last 12 months**: for each category with a budget, the full months when it was kept or exceeded, and your average. From 3 months on, an amount is suggested when the budget is often exceeded or always far from reached; change it in Categories and rules.
- **Spending over time**: up to 7 categories together, or the total, over 12 months, 3 years, or year by year (up to 20 years) as an average per full month. Pick Income to see it instead. Click a line in the legend to hide it, and again to show it.

**Exporting**: "Export", at the top, offers three files for the displayed period. The PDF report is made to be read, printed or sent: the figures, the charts of the spending, the income and spending by category, the budgets, the comparison picked in the Comparison tab and the payments. From the list, it covers the whole year. It always shows the amounts, even when you hide them in the app. It lists at most the 2,000 latest payments; the Excel file has them all. The Excel file is made to work on the figures: a sheet for the summary (income, spending, saved, invested, checked), two for the categories of the spending and of the income month by month, and one for the payments. The CSV file only holds the payments, for another application. In the Excel and CSV files, money out is negative.

**Payments without category**: the "To categorize" button lists them all, whatever their date, on [Transactions](/dashboard/transactions), with the category to pick in each row. When the same counterparty has other payments in the list, a rule is offered to categorize them all at once. It is in the Transactions tab and on the page of an account or a broker (for its payments only), and disappears once everything has a category. On Transactions, the filters also offer every category. Money received is not listed: without a category, it goes to "Other income".

**How a payment gets its category**, the first that applies:

1. the category **you chose** on the payment, in the list of the page or on the page of the transaction. It is never changed by a rule or a synchronization; pick "Automatic" to undo it;
2. your **rules**: "counterparty contains *text*". Case and accents are ignored, and the longest text wins. When the bank gives no counterparty, the text is looked for in the remittance information;
3. **"Investments"** when the payment names one of your brokers (a broker of one of your accounts). Brokers where you also have a bank account are skipped, since a payment to them is not always an investment;
4. the **merchant category code** given by the bank, for card payments. Bank fees go to "Bank fees", interest and dividends to "Interest and dividends".

Otherwise the payment is "Uncategorized", or "Other income" for money received.

**Income**: salary, benefits, rent received, interest and dividends, sales, and the categories you add. To sort your salary every month, add a rule in Categories and rules: "counterparty contains *your employer*" → "Salary". A rule to an income category only applies to money received, and a rule to a spending category to money paid and card refunds. An income category has no budget.

**[Categories and rules](/dashboard/cash-flow/categories)**, opened from the Cash flow page, has three tabs: Spending, Income and Rules. Add, rename or delete categories (the pencil), pick an icon or your own image for each (it is reduced to a small thumbnail before being sent), and manage the rules. A new or edited rule applies to past payments too. Deleting a category deletes its rules, and its payments go back to their automatic category.

**Budgets**: edit a category to give it a monthly budget, in your analysis currency. After 3 full months, amounts are suggested from what you spent on it over the last 12: the average and the highest month. The list also suggests another amount when a budget is exceeded at least every other month, or always largely kept. The table by category then shows, for the month you pick, how much of it is spent and what is left. You are notified once per month when 80% then 100% of a budget is spent, after a bank synchronization or at the latest within a day; turn this off in Settings > Notifications > Alerts. An unspent amount is not carried over, and each month keeps its own budget. Editing a category (the pencil, or "History" under its name) lists all its budgets, the last one first: each amount applies from its month until the next one. "New amount" changes the budget without touching the past months. You can also correct an old amount or its month, or delete it: the budget before it then applies instead. Leave an amount empty for no budget from that month. A year adds up the budgets of its months.

**Backup**: the categories, their budgets (past ones included) and rules, the categories you chose by hand, the checked months and your choices of recurring payments are part of the backup of Profile > Data. Restoring it keeps the settings you already have and only fills what is missing. A budget is skipped when your analysis currency differs from the one of the backup. The counterparty and the merchant code given by the bank are not part of the backup: the restored payments may lose their automatic category.

**What is counted** as spending: withdrawals and fees. Internal transfers, income and the "Investments" category are left out: add a rule towards "Investments" for the transfers to a broker that is not recognized, or towards another category for a payment wrongly taken for an investment (e.g. car insurance from the insurer holding your life insurance). The "Investments" category can be renamed but not deleted. A **card refund** is deducted from its category; for a refund by bank transfer, choose its category by hand, under "Spending (refund)" in the list. A joint account counts for its full amount. Income is the rest of the money received, interest included.

## 6. Consent expiry (PSD2)

PSD2 limits how long an account access consent lasts: **between 90 and 180 days** depending on the bank. The expiry date of each connection is shown ("expires in N d").

Fihub notifies you **14 days, 7 days and 1 day** before the expiry, then when the consent has expired. A banner with a **Reconnect** button is also shown at the top of the app.

## 7. Renew the consent

Click **Reconnect** in the banner or **Renew** in the connection list: you go through your bank's authentication again and a new consent period starts. Your accounts and history are kept.

## 8. Revoke or delete

- **Deleting a connection** revokes the session at Enable Banking. Imported accounts and transactions are kept; tick "Archive the accounts" to hide them.
- **Removing the credentials** erases your application ID and key from Fihub.
- You can also revoke the access from the Enable Banking Control Panel or from your bank.

## 9. Troubleshooting

- `bank-credentials-invalid`: Enable Banking rejects the application ID or the key. Check that the key belongs to the application and that the environment (sandbox/production) is right.
- `bank-credentials-missing`: no credentials saved; enter them in Profile → Banks.
- `bank-private-key-invalid`: the file is not a valid PEM private key (it must start with `-----BEGIN PRIVATE KEY-----` or `-----BEGIN RSA PRIVATE KEY-----`).
- `bank-environment-invalid`: choose "Sandbox" or "Production".
- `bank-session-expired`: the consent has expired; renew the connection.
- `bank-state-invalid`: the return from the bank took too long (over 15 minutes) or was already used; start again.
- `bank-country-invalid` / `bank-aspsp-invalid`: unknown country or bank; pick them from the list.
- Error 503: Enable Banking or the bank is temporarily unavailable; try again later.
- Redirect error at Enable Banking: the registered redirect URL does not exactly match the one shown in Profile → Banks.

## 10. Security

Your private key is encrypted (AES-256-GCM) before being stored and is **never displayed again**: Fihub only shows the application ID and a partial fingerprint. The access granted by the bank is **read-only**: no payment can be initiated. Your bank credentials are only entered on your bank's website, never in Fihub.
