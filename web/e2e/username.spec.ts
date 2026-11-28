import { expect, test, uniq } from './helpers';

test('profile: change your username, then sign in with it; a taken one is refused', async ({ world }) => {
  const u = await world.newUser();
  const other = await world.newUser();
  const { page } = await u.open();
  await page.goto('/settings/profile');
  const field = page.getByLabel('Username');
  await expect(field).toHaveValue(u.username);

  await field.fill(other.username);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('That username is taken. Try another one.')).toBeVisible();

  const fresh = uniq('renamed');
  await field.fill(fresh);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved.', { exact: true }).last()).toBeVisible();
  const again = await world.signIn(fresh, u.password);
  expect((await again.get<{ username: string }>('/me')).username).toBe(fresh);
});
