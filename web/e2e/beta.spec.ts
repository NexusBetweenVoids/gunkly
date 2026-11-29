import { expect, test } from './helpers';

// The hosted service shows a Beta badge on sign-in and sign-up; self-hosted instances never do.
test('self-hosted: no Beta badge on sign-in or sign-up', async ({ world }) => {
  const page = await (await world.newContext()).newPage();
  await page.goto('/signin');
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  await expect(page.getByTestId('beta-badge')).toHaveCount(0);
  await page.goto('/signup');
  await expect(page.getByRole('heading', { name: 'Create an account' })).toBeVisible();
  await expect(page.getByTestId('beta-badge')).toHaveCount(0);
});

test('hosted mode: Beta badge in the sign-in and sign-up headings', async ({ world }) => {
  const page = await (await world.newContext()).newPage();
  await page.route('**/api/v1/instance', async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    body.hostedMode = true;
    await route.fulfill({ response: res, json: body });
  });
  await page.goto('/signin');
  await expect(page.getByRole('heading', { name: 'Sign in Beta' })).toBeVisible();
  await page.goto('/signup');
  await expect(page.getByRole('heading', { name: 'Create an account Beta' })).toBeVisible();
});
