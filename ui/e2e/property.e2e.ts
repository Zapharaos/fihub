import {expect, Locator, test} from '@playwright/test';
import {addTransactions, createAccount, createUser, login, newSymbol} from './helpers';

const lastYear = new Date().getFullYear() - 1;

/** A dialog takes the focus once open: typing before that ends in its first field. */
const opened = (dialog: Locator) => expect(dialog.locator(':focus')).toHaveCount(1);

test('a property and its loan give the net worth, for the share of the user', async ({page}) => {
  const user = createUser();
  await login(page, user);
  await addTransactions(page, await createAccount(page, user, 'Broker account'), newSymbol(), [
    {date: `${lastYear}-01-15`, type: 'BUY', quantity: '10', price: '1000'},
  ]);
  await expect.poll(async () => (await (await page.request.get('/api/v1/portfolio/positions')).json()).totals?.market_value).toBe('1000');

  await page.goto('/dashboard/property');
  await page.getByRole('button', {name: 'Add a property'}).click();
  let dialog = page.getByRole('dialog', {name: 'New property'});
  await opened(dialog);
  await dialog.getByLabel('Name').fill('Flat');
  await dialog.getByLabel('Purchase date').fill(`01/15/${lastYear}`);
  await dialog.getByLabel('Purchase date').press('Tab');
  await dialog.getByLabel('Purchase price').fill('150000');
  await dialog.getByLabel('Your share (%)').fill('50');
  await dialog.getByRole('button', {name: 'Add an estimate'}).click();
  await expect(dialog.getByLabel('Date of the estimate')).toHaveValue(/\d/); // today
  await dialog.getByLabel('Estimated value').fill('200000');
  await dialog.getByRole('button', {name: 'Create'}).click();
  await expect(dialog).toBeHidden();

  // a payment equal to the interest: the whole amount is owed until the end
  await page.getByRole('button', {name: 'Add a loan'}).click();
  dialog = page.getByRole('dialog', {name: 'New loan'});
  await opened(dialog);
  await dialog.getByRole('combobox', {name: 'None'}).click();
  await page.getByRole('option', {name: 'Flat'}).click();
  await expect(dialog.getByLabel('Your share (%)')).toHaveValue('50');
  await dialog.getByLabel('Name').fill('Mortgage');
  await dialog.getByLabel('Amount borrowed').fill('120000');
  await dialog.getByLabel('Yearly rate (%)').fill('1,2');
  await dialog.getByLabel('Duration (months)').fill('240');
  await dialog.getByLabel('Monthly payment, without insurance').fill('120');
  await dialog.getByRole('button', {name: 'Create'}).click();
  await expect(dialog).toBeHidden();

  const totals = page.getByTestId('property-totals');
  await expect(totals).toContainText('€100,000.00');
  await expect(totals).toContainText('€60,000.00');
  await expect(totals).toContainText('€40,000.00');

  // 20,000 repaid early today
  await page.getByTestId('loans').getByRole('button', {name: 'Edit Mortgage'}).click();
  dialog = page.getByRole('dialog', {name: 'Edit the loan'});
  await opened(dialog);
  await dialog.getByRole('button', {name: 'Add a change'}).click();
  await dialog.getByLabel('Capital repaid early').fill('20000');
  await dialog.getByLabel('New yearly rate (%)').fill('0,9');
  await dialog.getByRole('button', {name: 'Save'}).click();
  await expect(dialog).toBeHidden();
  await expect(totals).toContainText('€50,000.00');
  await expect(page.getByTestId('loans')).toContainText(/0\.9\s%/);

  await page.goto('/dashboard');
  await expect(page.getByTestId('net-worth')).toContainText('€51,000.00'); // 1,000 + 100,000 - 50,000
  await page.getByRole('radio', {name: 'Net worth'}).or(page.getByRole('button', {name: 'Net worth', exact: true})).first().click();
  await expect(page.getByRole('img', {name: 'Net worth'})).toBeVisible();
});
