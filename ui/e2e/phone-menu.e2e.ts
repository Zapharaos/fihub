import {expect, test} from '@playwright/test';
import {createUser, login} from './helpers';

test.use({viewport: {width: 390, height: 844}});

test('the menu of the bottom bar opens every page on a phone', async ({page}) => {
  await login(page, createUser());
  const menu = page.locator('app-bottom-nav').getByRole('button', {name: 'Menu'});

  // same layout, then pages with a layout of their own
  for (const path of ['/dashboard/accounts', '/settings', '/notifications']) {
    await menu.click(); // fails when something is left over the page
    await page.locator(`.p-drawer a[href="${path}"]`).click();
    await expect(page).toHaveURL(new RegExp(`${path}$`));
    await expect(page.locator('.p-drawer-mask')).toHaveCount(0);
    await expect(page.locator('.p-drawer')).toBeHidden();
  }
});
