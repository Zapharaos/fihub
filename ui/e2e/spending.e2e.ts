import {readFileSync} from 'node:fs';
import {expect, test} from '@playwright/test';
import {createUser, login, post} from './helpers';

test('a rule and a manual choice categorize the payments of the month', async ({page, browser}) => {
  test.slow(); // one long journey
  const user = createUser();
  await login(page, user);
  const account = await post<{id: string}>(page, '/account', {broker_id: user.brokerId, name: 'Current account', type: 'bank', currency: 'EUR'});
  const today = new Date().toISOString().slice(0, 10);
  const month = `/dashboard/cash-flow/${today.slice(0, 7)}`;
  for (const [notes, price] of [['VETERINARY CLINIC', '40'], ['CORNER SHOP', '25']]) {
    await post(page, '/transaction', {account_id: account.id, date: `${today}T00:00:00Z`, transaction_type: 'WITHDRAWAL',
      quantity: price, price, currency: 'EUR', fee: '0', fee_currency: 'EUR', notes});
  }

  await page.goto(month);
  const categories = page.getByTestId('spending-categories');
  const tab = (name: string) => page.getByRole('tab', {name}).click();
  await expect(categories.getByRole('row', {name: 'Uncategorized'})).toContainText('€65.00');

  // every payment without category, also from the page of the account
  await page.goto(`/dashboard/accounts/${account.id}`);
  await page.getByRole('button', {name: 'To categorize (2)'}).click();
  await expect(page).toHaveURL(/category_id=none/);
  await expect(page.getByRole('combobox', {name: /^Category of/})).toHaveCount(2);
  await page.getByRole('combobox', {name: 'Category of CORNER SHOP'}).click();
  await page.getByRole('option', {name: 'Travel'}).click();
  await expect(page.getByRole('combobox', {name: /^Category of/})).toHaveCount(1);
  await expect(page.getByRole('combobox', {name: 'Category of VETERINARY CLINIC'})).toBeVisible();
  // without the filter: a category, or the list to pick one, instead of the quantity and the unit price
  await page.getByRole('button', {name: 'Clear all'}).click();
  await expect(page.getByRole('row', {name: /CORNER SHOP/})).toContainText('Travel');
  await expect(page.getByRole('combobox', {name: /^Category of/})).toHaveCount(1);
  // the filter of the side panel
  await page.getByRole('button', {name: 'Filters'}).click();
  await page.locator('p-multiselect').filter({has: page.locator('#f-categories')}).click();
  await page.getByRole('option', {name: 'Travel'}).click();
  await expect(page).toHaveURL(/category_id=[0-9a-f-]{36}/);
  await expect(page.locator('tbody').getByRole('row', {name: /VETERINARY CLINIC/})).toHaveCount(0);
  await page.goto(month);
  await tab('Transactions');
  await expect(page.getByRole('button', {name: 'To categorize (1)'})).toBeVisible();

  // a category of one's own, assigned by a rule
  await page.getByRole('link', {name: 'Cash flow'}).last().click(); // back to the list of the months
  await expect(page).toHaveURL(/cash-flow$/);
  const months = page.getByTestId('spending-months');
  await expect(months.getByRole('row', {name: /In progress 1 to categorize/})).toContainText('€65.00');
  await page.getByRole('button', {name: 'Categories and rules'}).click();
  await page.getByTestId('categories').getByRole('button', {name: 'Add'}).click();
  await page.getByRole('textbox', {name: 'Name'}).fill('Pets');
  await page.getByRole('button', {name: /^Icon/}).click();
  await page.getByRole('button', {name: '🐾'}).click();
  await page.getByRole('spinbutton', {name: 'Amount per month'}).fill('30');
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(page.getByTestId('categories').getByRole('listitem').filter({hasText: 'Pets'})).toContainText('€30.00 per month');
  await expect(page.getByTestId('categories').getByText('Pets', {exact: true})).toBeVisible();
  // another icon for a default category, which keeps its name
  await page.getByRole('button', {name: 'Edit Groceries'}).click();
  await page.getByRole('dialog').getByRole('button', {name: /^Icon/}).click();
  await page.getByRole('button', {name: '🥐'}).click();
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(page.getByTestId('categories').getByRole('listitem').filter({hasText: 'Groceries'})).toContainText('🥐');
  // an image of one's own, reduced by the browser
  await page.getByRole('button', {name: 'Edit Travel'}).click();
  await page.getByRole('dialog').getByRole('button', {name: /^Icon/}).click();
  await page.locator('input[type=file]').setInputFiles({name: 'logo.svg', mimeType: 'image/svg+xml',
    buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="400" height="200"><rect width="400" height="200" fill="red"/></svg>')});
  await expect(page.getByRole('dialog').locator('form img')).toBeVisible();
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(page.getByTestId('categories').getByRole('listitem').filter({hasText: 'Travel'}).locator('img')).toHaveAttribute('src', /^data:image\/webp/);
  await tab('Rules');
  await expect(page).toHaveURL(/tab=rules/);
  await page.getByPlaceholder('Counterparty contains').fill('veterinary');
  await page.getByTestId('rules').getByRole('combobox').click();
  await page.getByRole('option', {name: 'Pets'}).click();
  await page.getByTestId('rules').getByRole('button', {name: 'Add'}).click();
  await expect(page.getByTestId('rules')).toContainText('veterinary');
  await page.getByRole('button', {name: 'Edit veterinary'}).click();
  await page.getByTestId('rules').getByRole('listitem').getByRole('textbox').fill('veterinary clinic');
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(page.getByTestId('rules')).toContainText('veterinary clinic');

  await page.goto(month);
  await expect(categories.getByRole('row', {name: 'Pets'})).toContainText('€40.00');
  await expect(categories.getByRole('row', {name: 'Pets'})).toContainText('🐾');
  await tab('Transactions');
  await expect(page.getByTestId('spending-payments').locator('app-entity-avatar').first()).toBeVisible();

  // the other payment by hand
  await page.getByRole('combobox', {name: 'Category of CORNER SHOP'}).click();
  await page.getByRole('option', {name: 'Groceries'}).click();
  await expect(page.getByTestId('spending-payments')).toContainText('Chosen by you');
  await tab('Summary');
  await expect(categories.getByRole('row', {name: 'Groceries'})).toContainText('€25.00');
  await expect(categories.getByRole('row', {name: /^Spending/})).toContainText('€65.00');

  // the month: its breakdown, and its pace next to the month before
  await expect(page.getByTestId('spending-distribution').getByRole('listitem').filter({hasText: 'Pets'})).toContainText('€40.00');
  await expect(page.getByTestId('spending-pace').getByRole('listitem')).toHaveCount(2);

  // the chart of the year follows the selected category
  await page.goto('/dashboard/cash-flow');
  await expect(page.getByTestId('cash-flow-distribution').getByRole('listitem').filter({hasText: 'Pets'})).toContainText('€40.00');
  await months.getByRole('row', {name: /^Total/}).click();
  await expect(page).toHaveURL(new RegExp(`cash-flow/${today.slice(0, 4)}$`));
  const chart = page.getByTestId('spending-chart');
  await expect(chart.getByRole('listitem')).toHaveText(['Pets', 'Groceries']);
  // hidden from the list, then shown again from the legend: both match
  const pets = chart.getByRole('button', {name: 'Pets'});
  const bars = chart.locator('svg g rect');
  await expect(bars).toHaveCount(2);
  await chart.getByText('All categories').click();
  await page.getByRole('option', {name: 'Pets'}).click();
  await page.keyboard.press('Escape');
  await expect(pets).toHaveAttribute('aria-pressed', 'false');
  await expect(bars).toHaveCount(1);
  await expect(chart).toContainText('1 of 2 categories');
  await expect(categories.getByRole('row', {name: /^Spending/})).toContainText('€65.00');
  await pets.click();
  await expect(bars).toHaveCount(2);
  await expect(chart).toContainText('All categories');
  await categories.getByRole('button', {name: 'Groceries'}).click();
  await expect(page).toHaveURL(/tab=payments/);
  await expect(page.getByTestId('spending-payments')).toContainText('CORNER SHOP');
  await expect(page.getByTestId('spending-payments')).not.toContainText('VETERINARY CLINIC');
  await tab('Summary');
  await expect(chart.getByRole('listitem')).toHaveText(['Groceries']);

  await chart.getByRole('button', {name: 'Lines'}).click();
  await expect(chart.locator('app-line-chart svg path')).toHaveCount(1);
  await chart.getByRole('button', {name: 'Show all'}).click();
  await expect(chart.locator('app-line-chart svg path')).toHaveCount(2);
  await pets.click();
  await expect(pets).toHaveAttribute('aria-pressed', 'false');
  await expect(chart.locator('app-line-chart svg path')).toHaveCount(1);

  // the last 12 months
  await page.goto('/dashboard/cash-flow');
  await page.getByRole('combobox', {name: 'Year'}).click();
  await page.getByRole('option', {name: 'Last 12 months'}).click();
  await expect(months.locator('tbody').getByRole('row')).toHaveCount(12);
  await months.getByRole('row', {name: /^Total/}).click();
  await expect(page).toHaveURL(/last-12-months$/);
  await expect(categories.getByRole('columnheader', {name: 'Per month'})).toBeVisible();
  await expect(categories.getByRole('row', {name: /^Spending/})).toContainText('€65.00');
  await tab('Transactions');
  await expect(page.getByTestId('spending-payments')).toContainText('CORNER SHOP');

  // a budget, exceeded this month
  await page.goto('/dashboard/cash-flow/categories');
  await page.getByRole('button', {name: 'Edit Pets'}).click();
  await page.getByRole('spinbutton', {name: 'Amount per month'}).fill('32.5');
  // its history: an amount from the month before, corrected, then deleted
  const amounts = page.getByRole('spinbutton', {name: 'Amount per month'});
  await page.getByRole('button', {name: 'New amount'}).click();
  await amounts.first().fill('20');
  await page.getByRole('button', {name: 'Save'}).click();
  const petsRow = page.getByTestId('categories').getByRole('listitem').filter({hasText: 'Pets'});
  await expect(petsRow).toContainText('€32.50 per month');
  await petsRow.getByRole('button', {name: 'History (2)'}).click();
  await expect(amounts.first()).toHaveValue(/32\.5/);
  await amounts.last().fill('21');
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await petsRow.getByRole('button', {name: 'History (2)'}).click();
  await expect(amounts.last()).toHaveValue(/21/);
  await page.getByRole('dialog').getByRole('button', {name: 'Delete 2'}).click();
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(petsRow.getByRole('button', {name: /^History/})).toHaveCount(0);
  await expect(petsRow).toContainText('€32.50 per month');
  await page.goto(month);
  await expect(categories.getByRole('row', {name: 'Pets'})).toContainText('€7.50 over €32.50');
  await expect(categories.getByRole('progressbar', {name: 'Budget of Pets'})).toHaveAttribute('aria-valuenow', '123');

  // the month checked, changed by another category, then checked again
  const check = page.getByTestId('spending-check');
  await page.getByRole('button', {name: 'Mark as checked'}).click();
  await expect(check).toContainText('Checked on');
  await tab('Transactions');
  const payments = page.getByTestId('spending-payments');
  await payments.getByRole('combobox', {name: 'Category of CORNER SHOP'}).click();
  await page.getByRole('option', {name: 'Leisure'}).click();
  await expect(page.getByText('changed since you checked it')).toBeVisible();
  await payments.getByRole('combobox', {name: 'Category of CORNER SHOP'}).click();
  await page.getByRole('option', {name: 'Groceries'}).click();
  await expect(check).toContainText('Checked on');

  await check.getByRole('button', {name: 'Remove the check'}).click();
  await expect(check).toHaveCount(0);
  await page.getByRole('button', {name: 'Mark as checked'}).click();
  await expect(check).toContainText('Checked on');

  // figures and comparison: a payment of the previous month, and an income
  const previous = new Date(Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth() - 1, 15)).toISOString();
  for (const [date, type, price] of [[previous, 'WITHDRAWAL', '15'], [`${today}T00:00:00Z`, 'DEPOSIT', '100']]) {
    await post(page, '/transaction', {account_id: account.id, date, transaction_type: type,
      quantity: price, price, currency: 'EUR', fee: '0', fee_currency: 'EUR', notes: 'VETERINARY CLINIC 2'});
  }
  await page.goto(month);
  await page.getByRole('button', {name: 'Check again'}).click();
  await expect(check).toContainText('Checked on');
  await tab('Comparison');
  await page.getByRole('combobox', {name: 'Compare with'}).click();
  await page.getByRole('option', {name: /^Previous month/}).click();
  const comparison = page.getByTestId('spending-comparison');
  await expect(comparison).toContainText('You spent');
  await expect(comparison.getByRole('listitem').filter({hasText: 'Groceries'})).toContainText('€0.00 → €25.00');

  // the month before, on the same tab
  await page.getByRole('button', {name: 'Previous period'}).click();
  await expect(page).toHaveURL(new RegExp(`${previous.slice(0, 7)}.*tab=comparison`));
  await expect(comparison).toBeVisible();
  await page.getByRole('button', {name: 'Next period'}).click();
  await expect(comparison.getByRole('listitem').filter({hasText: 'Groceries'})).toBeVisible();
  await expect(page.getByRole('button', {name: 'Next period'})).toBeDisabled();

  // the categories over time: the biggest ones, then one more
  await page.goto('/dashboard/cash-flow?tab=analysis');
  const evolution = page.getByTestId('spending-evolution');
  await expect(evolution.getByRole('listitem').filter({hasText: 'Pets'})).toBeVisible();
  await evolution.locator('p-multiselect').click();
  await page.getByRole('option', {name: 'Total'}).click();
  await expect(evolution.getByRole('listitem').filter({hasText: 'Total'})).toBeVisible();
  await page.keyboard.press('Escape');
  // hidden from the legend, which matches the list
  await expect(evolution).toContainText('3 line(s)');
  await evolution.getByRole('button', {name: 'Pets'}).click();
  await expect(evolution).toContainText('2 line(s)');
  await expect(evolution.locator('app-line-chart svg path')).toHaveCount(2);
  await evolution.getByRole('button', {name: 'Pets'}).click();
  await expect(evolution.locator('app-line-chart svg path')).toHaveCount(3);
  await evolution.getByRole('button', {name: 'Income', exact: true}).click();
  await expect(evolution.getByRole('listitem')).toHaveText(['Other income']);

  // the income, next to the spending
  const kind = (name: string) => page.getByRole('button', {name, exact: true}).click();
  await page.goto(month);
  await expect(categories.getByRole('row', {name: /^Income/})).toContainText('€100.00');
  await expect(categories.getByRole('row', {name: 'Pets'})).toBeVisible();
  await categories.getByRole('button', {name: 'Other income'}).click();
  await expect(payments).toContainText('+€100.00');
  await expect(payments).not.toContainText('CORNER SHOP');
  await page.getByRole('button', {name: 'Show all'}).click();
  await expect(payments).toContainText('CORNER SHOP');
  await kind('Income');
  await expect(page).toHaveURL(/kind=income/);
  await expect(payments.getByRole('combobox', {name: /^Category of/})).toHaveCount(1); // not the payments
  await payments.getByRole('combobox', {name: 'Category of VETERINARY CLINIC 2'}).click();
  await expect(page.getByRole('option', {name: 'Travel'})).toBeVisible(); // a refund
  await page.getByRole('option', {name: 'Salary'}).click();
  await expect(payments).toContainText('Chosen by you');
  await tab('Comparison');
  await page.getByRole('combobox', {name: 'Compare with'}).click();
  await page.getByRole('option', {name: /^Previous month/}).click();
  await expect(comparison).toContainText('You received €100.00 more.');
  await expect(comparison).toContainText('You spent €50.00 more.');
  await tab('Summary');
  await expect(categories.getByRole('row', {name: 'Salary'})).toContainText('€100.00');
  await page.getByRole('button', {name: 'Check again'}).click();
  await expect(check).toContainText('Checked on');
  // a category of one's own, without budget
  await page.goto('/dashboard/cash-flow/categories?tab=income');
  const incomeCategories = page.getByTestId('income-categories');
  await incomeCategories.getByRole('button', {name: 'Add'}).click();
  await expect(page.getByTestId('budgets')).toHaveCount(0);
  await page.getByRole('textbox', {name: 'Name'}).fill('Bonus');
  await page.getByRole('button', {name: 'Save'}).click();
  await expect(incomeCategories).toContainText('Bonus');
  await page.getByRole('button', {name: 'Edit Sales'}).click();
  await page.getByRole('dialog').getByRole('button', {name: 'Delete'}).click();
  await page.getByRole('alertdialog').getByRole('button', {name: 'Delete'}).click();
  await expect(incomeCategories).not.toContainText('Sales');
  await expect(page.getByRole('dialog')).toHaveCount(0);

  // the analysis: a recurring payment due today, hidden, found again, then one added by hand
  const monthsAgo = (count: number) => {
    const date = new Date(`${today.slice(0, 7)}-01T00:00:00Z`);
    date.setUTCMonth(date.getUTCMonth() - count);
    return date.toISOString();
  };
  for (const count of [3, 2, 1]) {
    await post(page, '/transaction', {account_id: account.id, date: monthsAgo(count), transaction_type: 'WITHDRAWAL',
      quantity: '30', price: '30', currency: 'EUR', fee: '0', fee_currency: 'EUR', notes: `CITY GYM ${count}42`});
  }
  await page.goto(month);
  await expect(page.getByTestId('spending-forecast')).toContainText('Recurring payments to come');
  await page.goto('/dashboard/cash-flow');
  await expect(months.getByRole('row', {name: /In progress/})).toHaveCount(0);
  await expect(months.locator('tbody').getByRole('row').first()).toContainText('Checked');
  await tab('Analysis');
  await expect(page).toHaveURL(/tab=analysis/);
  await expect(page.getByTestId('spending-budget-history')).toContainText('No full month with a budget yet'); // the one of Pets starts this month
  const recurring = page.getByTestId('spending-recurring');
  await expect(recurring.getByRole('row', {name: /CITY GYM/})).toContainText('Monthly');
  await recurring.getByRole('combobox', {name: /^Frequency of CITY GYM/}).click();
  await page.getByRole('option', {name: 'Quarterly'}).click();
  await expect(recurring).toContainText('or €120.00 per year');
  await recurring.getByRole('button', {name: /^CITY GYM.*is not a recurring payment/}).click();
  await expect(recurring.getByRole('row', {name: /CITY GYM/})).toHaveCount(0);
  await recurring.getByText('Not recurring (1)').click();
  await recurring.getByRole('button', {name: 'Detect city gym again'}).click();
  await expect(recurring.getByRole('row', {name: /CITY GYM/})).toBeVisible();
  await recurring.getByRole('combobox', {name: 'Add a payee…'}).click();
  await page.getByRole('option', {name: 'CORNER SHOP'}).click();
  await expect(recurring.getByRole('row', {name: /CORNER SHOP/})).toContainText('€25.00');
  await page.goto(month);

  // the export
  const exportAs = async (format: RegExp) => {
    await page.getByRole('button', {name: /Export$/}).click();
    const download = page.waitForEvent('download');
    await page.getByRole('dialog').getByRole('button', {name: format}).click();
    return download;
  };
  expect((await exportAs(/^Excel/)).suggestedFilename()).toBe(`fihub_spending_${today.slice(0, 7)}.xlsx`);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  const pdf = await exportAs(/^PDF/);
  expect(pdf.suggestedFilename()).toBe(`fihub_spending_${today.slice(0, 7)}.pdf`);
  expect(readFileSync(await pdf.path(), 'latin1')).toMatch(/^%PDF-/);
  // the page the PDF is made of
  const reader = await browser.newPage();
  await reader.setContent(await (await page.request.get(`/api/v1/export/spending?format=html&lang=en&month=${today.slice(0, 7)}`)).text());
  await expect(reader.locator('figure')).toHaveCount(2);
  await expect(reader.getByRole('row', {name: /Pets.*€7\.50 over €32\.50/})).toBeVisible();
  await expect(reader.getByRole('row', {name: /CORNER SHOP.*Current account.*Groceries.*€25\.00/})).toBeVisible();
  await reader.close();

  // the backup, restored by another user
  const backup = await page.request.get('/api/v1/export/profile');
  expect(backup.ok()).toBe(true);
  const context = await browser.newContext();
  const other = await context.newPage();
  await login(other, createUser());
  const ready = other.waitForResponse('**/api/v1/export/tree'); // sent once Angular runs the page
  await other.goto('/profile/data');
  await ready;
  await other.locator('input[type=file]').setInputFiles({name: 'backup.json', mimeType: 'application/json', buffer: await backup.body()});
  await other.getByRole('button', {name: /Import$/}).click();
  await expect(other.getByText('Import result')).toBeVisible();
  await expect(other.getByText(/error\(s\)/)).toHaveCount(0);
  await other.goto(month);
  const restored = other.getByTestId('spending-categories');
  await expect(restored.getByRole('row', {name: 'Pets'})).toContainText('€7.50 over €32.50');
  await expect(restored.getByRole('row', {name: 'Groceries'})).toContainText('€25.00');
  await expect(other.getByTestId('spending-check')).toContainText('Checked on');
  await other.goto('/dashboard/cash-flow?tab=analysis');
  await expect(other.getByTestId('spending-recurring').getByRole('combobox', {name: 'Frequency of CORNER SHOP'})).toBeVisible();
  await other.goto(`${month}?tab=payments`);
  await expect(other.getByTestId('spending-payments')).toContainText('Chosen by you');
  await other.getByRole('button', {name: 'Income', exact: true}).click();
  await expect(other.getByRole('combobox', {name: /^Category of VETERINARY/})).toContainText('Salary');
  await other.goto('/dashboard/cash-flow/categories?tab=income');
  await expect(other.getByTestId('income-categories')).toContainText('Bonus');
  await context.close();

  // the category on the page of the transaction
  await tab('Transactions');
  await payments.getByRole('link', {name: 'CORNER SHOP'}).click();
  const category = page.getByTestId('transaction-category');
  await expect(category).toContainText('Groceries');
  await category.getByRole('combobox').click();
  await page.getByRole('option', {name: 'Automatic'}).click();
  await expect(category).toContainText('Uncategorized');
});
