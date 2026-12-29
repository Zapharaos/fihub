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

test('the public pages arrive complete, in the language of the visitor', async ({request}) => {
  const html = async (path: string, headers: Record<string, string>) => (await request.get(path, {headers})).text();

  // Every page, not only the first one rendered, holds the styles of the buttons
  for (const path of ['/', '/auth', '/privacy']) {
    const page = await html(path, {'Accept-Language': 'fr-FR,fr;q=0.9'});
    expect(page).toContain('<html lang="fr"');
    expect(page).toContain('data-primeng-style-id="button-style"');
    expect(page).toContain('Se connecter');
  }
  expect(await html('/', {'Accept-Language': 'fr-FR'})).toContain('assets/screenshots/dashboard-dark-fr.webp');
  // The language chosen in the app comes before the one of the browser
  expect(await html('/', {'Accept-Language': 'fr-FR', Cookie: 'language=en'})).toContain('Sign in');
  expect(await html('/', {'Accept-Language': 'fr-FR', Cookie: 'language=en'})).toContain('assets/screenshots/dashboard-dark.webp');
});
