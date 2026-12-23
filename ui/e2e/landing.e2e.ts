import {expect, test} from '@playwright/test';
import {createUser, login} from './helpers';

test('the landing page is not shown to a signed-in user before the dashboard', async ({page, request}) => {
  await login(page, createUser());
  // The HTML of the server, displayed until the app has started
  expect(await (await page.request.get('/')).text()).not.toContain('<app-home');
  await page.goto('/');
  await expect(page).toHaveURL(/\/dashboard$/);

  // no cookie, or an expired session
  expect(await (await request.get('/')).text()).toContain('<app-home');
  await page.request.post('/api/v1/auth/logout', {headers: {'X-Requested-With': 'fihub'}});
  await page.context().addCookies([{name: 'fihub_token', value: 'expired', url: page.url()}]);
  await page.goto('/');
  await expect(page.locator('app-home')).toBeVisible();
});
