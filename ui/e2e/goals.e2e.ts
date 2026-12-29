import {expect, test} from '@playwright/test';
import {addTransactions, createAccount, createUser, login, newSymbol} from './helpers';

const year = new Date().getFullYear();

test('a goal shows its progress and projection, then is edited and deleted', async ({page}) => {
  const user = createUser();
  await login(page, user);
  await addTransactions(page, await createAccount(page, user, 'Broker account'), newSymbol(), [
    {date: `${year - 1}-01-15`, type: 'BUY', quantity: '10', price: '1000'},
  ]);
  await expect.poll(async () => (await (await page.request.get('/api/v1/portfolio/positions')).json()).totals?.market_value).toBe('1000');

  await page.goto('/dashboard/goals');
  await page.getByRole('button', {name: 'Add a goal'}).click();
  let dialog = page.getByRole('dialog', {name: 'New goal'});
  await expect(dialog.locator(':focus')).toHaveCount(1); // typing before that ends in the first field
  await dialog.getByLabel('Name').fill('House');
  await dialog.getByLabel('Target amount').fill('10000');
  await dialog.getByLabel('Target date').fill(`01/15/${year + 10}`);
  await dialog.getByLabel('Target date').press('Tab');
  await dialog.getByLabel('Monthly saving').fill('1');
  await dialog.getByRole('button', {name: 'Create'}).click();
  await expect(dialog).toBeHidden();

  const goal = page.getByTestId('goal');
  await expect(goal).toContainText('Behind');
  await expect(goal).toContainText('€1,000.00');
  await expect(goal).toContainText(/10(\.0)?\s?%/);
  await expect(goal.getByRole('img', {name: 'Projection of House'})).toBeVisible();

  await goal.getByRole('button', {name: 'Edit House'}).click();
  dialog = page.getByRole('dialog', {name: 'Edit the goal'});
  await expect(dialog.locator(':focus')).toHaveCount(1);
  await dialog.getByLabel('Monthly saving').fill('500');
  await dialog.getByRole('button', {name: 'Save'}).click();
  await expect(dialog).toBeHidden();
  await expect(goal).toContainText('On track');

  await goal.getByRole('button', {name: 'Delete House'}).click();
  await page.getByRole('alertdialog').getByRole('button', {name: 'Delete'}).click();
  await expect(goal).toBeHidden();
  await expect(page.getByText('No goal yet.')).toBeVisible();
});
