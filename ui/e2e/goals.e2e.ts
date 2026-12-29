import {expect, test} from '@playwright/test';
import {addTransactions, createAccount, createUser, login, newSymbol} from './helpers';

const year = new Date().getFullYear();

/** The 5th of a month, before the current one. */
const day = (monthsAgo: number) => new Date(Date.UTC(year, new Date().getMonth() - monthsAgo, 5)).toISOString().slice(0, 10);

test('a goal shows its history and its estimated date, then is edited and deleted', async ({page}) => {
  const user = createUser();
  await login(page, user);
  await addTransactions(page, await createAccount(page, user, 'Broker account'), newSymbol(), [
    {date: day(4), type: 'BUY', quantity: '10', price: '1000'},
    ...[3, 2, 1].map(m => ({date: day(m), type: 'BUY' as const, quantity: '1', price: '100'})),
  ]);
  await expect.poll(async () => (await (await page.request.get('/api/v1/portfolio/positions')).json()).totals?.market_value).toBe('1300');

  await page.goto('/dashboard/goals');
  await page.getByRole('button', {name: 'Add a goal'}).click();
  let dialog = page.getByRole('dialog', {name: 'New goal'});
  await expect(dialog.locator(':focus')).toHaveCount(1); // typing before that ends in the first field
  await dialog.getByLabel('Name').fill('House');
  await dialog.getByLabel('Target amount').fill('13000');
  await dialog.getByLabel('Target date').fill(`01/15/${year + 2}`);
  await dialog.getByLabel('Target date').press('Tab');
  await dialog.getByRole('button', {name: 'Create'}).click();
  await expect(dialog).toBeHidden();

  const goal = page.getByTestId('goal');
  await expect(goal).toContainText('Behind');
  await expect(goal).toContainText('€1,300.00');
  await expect(goal).toContainText(/10(\.0)?\s?%/);
  await expect(goal.getByTestId('goal-estimate')).toContainText('At €100.00 a month, reached around');
  await expect(goal.getByRole('img', {name: 'Progress of House'})).toBeVisible();
  await expect(goal.getByRole('img', {name: 'Saved each month'})).toBeVisible();

  // half of the deposits made since the second month
  await goal.getByRole('button', {name: 'Edit House'}).click();
  dialog = page.getByRole('dialog', {name: 'Edit the goal'});
  await expect(dialog.locator(':focus')).toHaveCount(1);
  await dialog.getByLabel('Save an amount').check();
  await dialog.getByLabel('Share for this goal').fill('50');
  await dialog.getByLabel('Target amount').fill('150');
  const [y, m] = day(3).split('-');
  await dialog.getByLabel('Followed since').fill(`${m}/01/${y}`);
  await dialog.getByLabel('Followed since').press('Tab');
  await dialog.getByRole('button', {name: 'Save'}).click();
  await expect(dialog).toBeHidden();
  await expect(goal).toContainText('Reached');
  await expect(goal).toContainText('€150.00');

  await goal.getByRole('button', {name: 'Delete House'}).click();
  await page.getByRole('alertdialog').getByRole('button', {name: 'Delete'}).click();
  await expect(goal).toBeHidden();
  await expect(page.getByText('No goal yet.')).toBeVisible();
});
