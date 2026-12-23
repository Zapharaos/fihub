import {expect, test} from '@playwright/test';
import {addTransactions, createAccount, createUser, login, newSymbol} from './helpers';

const lastYear = new Date().getFullYear() - 1;

test('the dashboard shows the value and the gains of the portfolio', async ({page}) => {
  const user = createUser();
  await login(page, user);
  await addTransactions(page, await createAccount(page, user, 'Broker account'), newSymbol(), [
    {date: `${lastYear}-01-15`, type: 'BUY', quantity: '10', price: '1000'},
    {date: `${lastYear}-06-15`, type: 'BUY', quantity: '5', price: '600'},
  ]);
  // computed in the background
  await expect.poll(async () => (await (await page.request.get('/api/v1/portfolio/positions')).json()).totals?.market_value).toBe('1800');

  await page.goto('/dashboard');
  const tile = (label: string) => page.locator('div', {has: page.locator('> span', {hasText: new RegExp(`^${label}$`)})});
  await expect(tile('Market value')).toContainText('€1,800.00'); // 15 shares at 120
  await expect(tile('Unrealized P&L')).toContainText('€200.00');
  await expect(tile('Realized P&L')).toContainText('€0.00');
});

test('the tax report shows the capital gains of the previous year', async ({page}) => {
  const user = createUser();
  const symbol = newSymbol();
  await login(page, user);
  await addTransactions(page, await createAccount(page, user, 'Taxed account'), symbol, [
    {date: `${lastYear - 1}-01-15`, type: 'BUY', quantity: '10', price: '1000'},
    {date: `${lastYear}-06-15`, type: 'SELL', quantity: '4', price: '600'},
  ]);

  await page.goto('/dashboard/tax');
  await expect(page.locator('#tax-year')).toContainText(String(lastYear));
  const sale = page.getByRole('row', {name: symbol});
  await expect(sale).toContainText('Taxed account');
  await expect(sale).toContainText('€600.00'); // proceeds
  await expect(sale).toContainText('€400.00'); // cost of the 4 shares
  await expect(sale).toContainText('€200.00'); // gain
});
