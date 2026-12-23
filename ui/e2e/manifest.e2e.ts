import {expect, test} from '@playwright/test';

test('the app can be added to the home screen of a phone', async ({page, request}) => {
  await page.goto('/');
  const href = await page.locator('link[rel="manifest"]').getAttribute('href');
  const manifest = await (await request.get(`/${href}`)).json();
  expect(manifest).toMatchObject({name: 'Fihub', display: 'standalone', start_url: '/dashboard'});

  const icons = [...manifest.icons.map((i: {src: string}) => i.src), await page.locator('link[rel="apple-touch-icon"]').getAttribute('href')];
  for (const icon of icons) {
    // an unknown file would answer the page of the app
    expect((await request.get(`/${icon}`)).headers()['content-type'], icon).toBe('image/png');
  }
});
