import {expect, test} from '@playwright/test';
import {createUser, login, submitLogin, totp, totpStep} from './helpers';

test('enable two-factor authentication, then log in with a code', async ({page}) => {
  const user = createUser();
  await login(page, user);

  await page.goto('/profile/security/two-factor');
  await page.locator('#two-factor-setup-password').fill(user.password);
  await page.getByRole('button', {name: 'Continue'}).click();
  const secret = await page.locator('code').innerText();
  const step = totpStep();
  await page.locator('p-input-otp input').first().click();
  await page.keyboard.type(totp(secret, step));
  await expect(page.getByRole('button', {name: 'I have saved them'})).toBeVisible();

  await page.context().clearCookies();
  await submitLogin(page, user);
  await expect(page.getByRole('heading', {name: 'Two-factor authentication'})).toBeVisible();

  // the code already used is refused, the password alone opens nothing
  await page.locator('p-input-otp input').first().click();
  await page.keyboard.type(totp(secret, step));
  await expect(page.getByText('Verification code is invalid.')).toBeVisible();
  expect((await page.request.get('/api/v1/user/me')).status()).toBe(401);

  // the next code is accepted ahead of time (clock drift tolerance): no need to wait for it
  await page.locator('p-input-otp input').first().click();
  await page.keyboard.type(totp(secret, step + 1));
  await expect(page).toHaveURL(/\/dashboard$/);
});
