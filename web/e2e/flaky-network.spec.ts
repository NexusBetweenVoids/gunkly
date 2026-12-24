// What the app does when a request fails or answers late: no duplicates, no lost settings, no mix-ups.
import { expect, test, uniq } from './helpers';

type Chore = { id: string; name: string; areaId: string | null; reminderPreset: string; schedule: { type: string; interval?: unknown } };

test('saving a new chore again after its reminders failed does not create it twice', async ({ world }) => {
  const u = await world.newUser();
  const { page } = await u.open();
  const h = await world.household(u);
  const name = uniq('Once ');
  await page.goto('/chores/new');
  await page.getByLabel('Name').fill(name);
  await page.getByRole('button', { name: /^Reminder/ }).click();
  const sheet = page.getByRole('dialog', { name: 'Reminder' });
  await sheet.getByLabel('Custom', { exact: true }).check();
  await sheet.getByRole('button', { name: 'Done' }).click();
  await page.route('**/chores/*/reminders', (r) => r.abort(), { times: 1 });
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('alert')).toBeVisible();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
  const chores = await u.api.get<Chore[]>(`/households/${h.id}/chores`);
  expect(chores.map((c) => [c.name, c.reminderPreset])).toEqual([[name, 'custom']]);
});

test('a chore whose reminders cannot be read is not offered for editing', async ({ world }) => {
  const u = await world.newUser();
  const { page } = await u.open();
  const h = await world.household(u);
  const c = await world.chore(u, h, { name: uniq('Keep ') });
  await u.api.call('PUT', `/households/${h.id}/chores/${c.id}/reminders`, { reminders: [{ kind: 'before', days: 2, minute: 600 }] });
  await page.route('**/chores/*/reminders', (r) => r.abort(), { times: 1 });
  await page.goto(`/chores/${c.id}/edit`);
  await expect(page.getByRole('alert')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save' })).toHaveCount(0);
  await page.reload();
  await expect(page.getByLabel('Name')).toHaveValue(c.name);
});

test('a template replaces the days picked before it', async ({ world }) => {
  const u = await world.newUser();
  const { page } = await u.open();
  const h = await world.household(u);
  await page.goto('/chores/new');
  await page.getByRole('button', { name: /^Repeat:/ }).click();
  const sheet = page.getByRole('dialog', { name: 'Repeat' });
  await sheet.getByRole('button', { name: 'Monday' }).click();
  await sheet.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('button', { name: /^Repeat:/ })).toContainText('Mon');
  await page.getByRole('button', { name: 'More…' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Change bedding' }).click();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Change bedding' })).toBeVisible();
  const [c] = await u.api.get<Chore[]>(`/households/${h.id}/chores`);
  expect(c.schedule).toMatchObject({ type: 'interval', interval: { every: 2, unit: 'week' } });
});

test('a late answer for the household just left is ignored', async ({ world }) => {
  const u = await world.newUser();
  const { page } = await u.open();
  const [a, b] = [await world.household(u), await world.household(u)];
  const [inA, inB] = [await world.chore(u, a, { name: uniq('InA ') }), await world.chore(u, b, { name: uniq('InB ') })];
  await page.goto('/');
  const pick = page.locator('#hh-switch');
  await pick.selectOption(b.id);
  await expect(page.getByRole('link', { name: inB.name })).toBeVisible();
  let release = () => {};
  const held = new Promise<void>((r) => (release = r));
  await page.route(`**/households/${a.id}/chores`, async (r) => {
    await held;
    await r.continue();
  });
  await pick.selectOption(a.id);
  await expect(page.getByRole('link', { name: inB.name })).toHaveCount(0);
  await pick.selectOption(b.id);
  await expect(page.getByRole('link', { name: inB.name })).toBeVisible();
  const answered = page.waitForResponse((r) => r.url().endsWith(`/households/${a.id}/chores`));
  release();
  await (await answered).finished();
  await page.waitForTimeout(200);
  await expect(page.getByRole('link', { name: inB.name })).toBeVisible();
  await expect(page.getByRole('link', { name: inA.name })).toHaveCount(0);
});
