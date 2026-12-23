import {expect, test} from '@playwright/test';
import {createAccount, createUser, login, newSymbol} from './helpers';

test('import a CSV file, its duplicates being skipped the second time', async ({page}) => {
  const user = createUser();
  const symbol = newSymbol();
  await login(page, user);
  await createAccount(page, user, 'Imported');
  const file = {
    name: 'transactions.csv', mimeType: 'text/csv',
    buffer: Buffer.from('date,type,asset_symbol,asset_name,quantity,price,currency\n'
      + `2024-01-15,BUY,${symbol},First asset,10,1000,EUR\n`
      + `2024-02-15,SELL,${symbol},First asset,4,600,EUR\n`),
  };
  const preview = async () => {
    const accounts = page.waitForResponse('**/api/v1/account?*');
    await page.goto('/dashboard/imports/new');
    await accounts; // a list still loading ignores the click
    await page.locator('#import-account').click();
    await page.getByRole('option', {name: 'Imported'}).click();
    await page.locator('#import-file').setInputFiles(file);
    await page.getByRole('button', {name: 'Next'}).click();
  };

  await preview();
  await expect(page.getByRole('row', {name: symbol})).toHaveCount(2);
  await page.getByRole('button', {name: 'Import 2 transaction(s)'}).click();
  await page.getByRole('button', {name: 'See the transactions'}).click();
  await expect(page).toHaveURL(/\/dashboard\/transactions/);
  await expect(page.getByRole('row', {name: symbol})).toHaveCount(2);

  await preview();
  await expect(page.getByRole('row', {name: symbol}).filter({hasText: 'Duplicate'})).toHaveCount(2);
});
