import { axe, expect, PASSWORD, test, uniq, ymd } from './helpers';

// The small things of daily use: joining, adding, skipping, moving, and where the keyboard goes.

test('joining by invite: how to be reminded comes first; a wrong username marks its field', async ({ world }) => {
  const owner = await world.newUser();
  const h = await world.household(owner);
  const inv = await owner.api.post<{ token: string }>(`/households/${h.id}/invites`, { role: 'member' });
  const page = await (await world.newContext()).newPage();
  await page.goto(`/invite/${inv.token}`);
  await page.getByLabel('Display name').fill('Bo');
  await page.getByLabel('Username').fill('bo!');
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Create account and join' }).click();
  const field = page.getByLabel('Username');
  await expect(field).toHaveAttribute('aria-invalid', 'true');
  await expect(field).toBeFocused();
  await expect(page.getByText(/That username can't be used/)).toBeVisible();

  await field.fill(uniq('bo'));
  await page.getByRole('button', { name: 'Create account and join' }).click();
  await expect(page.getByRole('heading', { name: `Welcome to ${h.name}` })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'How do you want to be reminded?' })).toBeVisible();
  await expect(page.getByRole('list', { name: 'Setup steps' })).toHaveCount(0);
  await axe(page, 'joined: reminders');
  await page.getByRole('button', { name: 'Go to my chores' }).click();
  await expect(page.getByRole('heading', { name: 'Chores', exact: true })).toBeVisible();
});

test('adding a chore: leaving asks first, saving leaves no form behind in Back', async ({ world }) => {
  const u = await world.newUser();
  await world.chore(u, await world.household(u), { name: 'Wipe counters' });
  const { page } = await u.open();
  await page.goto('/');
  await page.getByRole('link', { name: 'Add', exact: true }).click();
  await expect(page).toHaveTitle('Add chore · Gunkly');
  await expect(page.getByRole('heading', { name: 'Add chore' })).toBeFocused();
  // A chore the household has already is not suggested.
  const ideas = page.getByRole('group', { name: 'Start from a template' });
  await expect(ideas.getByRole('button').first()).toBeVisible();
  await expect(ideas.getByRole('button', { name: 'Wipe counters' })).toHaveCount(0);

  const name = uniq('Draft ');
  const field = page.getByLabel('Name', { exact: true });
  const ask = page.getByRole('dialog', { name: 'Leave without saving?' });
  await field.fill(name);
  await page.goBack();
  await expect(ask).toBeVisible();
  await ask.getByRole('button', { name: 'Keep editing' }).click();
  await expect(field).toHaveValue(name);
  await page.getByRole('link', { name: 'Calendar' }).click();
  await ask.getByRole('button', { name: 'Leave' }).click();
  await expect(page).toHaveURL(/\/calendar$/);

  // Untouched: no question.
  await page.getByRole('link', { name: 'Add', exact: true }).click();
  await expect(field).toHaveValue('');
  await page.getByRole('link', { name: 'Calendar' }).click();
  await expect(page).toHaveURL(/\/calendar$/);

  await page.getByRole('link', { name: 'Add', exact: true }).click();
  await field.fill(name);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page).toHaveTitle(`${name} · Gunkly`);
  // Editing goes back to the same page, and Back from there to where the adding started.
  await page.getByRole('link', { name: 'Edit chore' }).click();
  await field.fill(`${name} 2`);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { level: 1, name: `${name} 2` })).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(/\/calendar$/);
});

test('skip can be undone, also for an overdue chore; snooze offers a day and a week', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const c = await world.chore(u, h, {
    name: uniq('Skip '),
    schedule: { type: 'interval', interval: { every: 1, unit: 'week' }, anchor: 'from_scheduled', firstDue: ymd(-2) },
  });
  const due = async () => (await u.api.get<{ dueDate: string }>(`/households/${h.id}/chores/${c.id}`)).dueDate;
  const { page } = await u.open();
  await page.goto(`/chores/${c.id}`);
  await page.getByRole('button', { name: 'Skip once' }).click();
  await expect(page.getByText('Skipped to the next date.')).toBeVisible();
  expect(await due()).toBe(ymd(5));
  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await expect(page.getByText('Skip undone.')).toBeVisible();
  expect(await due()).toBe(ymd(-2));

  const snooze = page.getByRole('button', { name: 'Snooze', exact: true });
  await snooze.click();
  await page.getByRole('dialog').getByRole('button', { name: 'Tomorrow' }).click();
  await expect(page.getByText('Snoozed.')).toBeVisible();
  expect(await due()).toBe(ymd(1));

  // Undo still works from another page, and the list there follows.
  await page.getByRole('button', { name: 'Skip once' }).click();
  await expect(page.getByText('Skipped to the next date.')).toBeVisible();
  await page.getByRole('link', { name: 'Home' }).click();
  const row = page.getByRole('listitem').filter({ hasText: c.name });
  await expect(row).toBeVisible();
  await expect(row).not.toContainText('Tomorrow');
  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await expect(row).toContainText('Tomorrow');

  // The next message replaces a plain one, and each can be closed.
  await expect(page.locator('.toast')).toHaveCount(1);
  await page.getByRole('button', { name: 'Dismiss' }).click();
  await expect(page.locator('.toast')).toHaveCount(0);
});

test('two people with the same initial; Mine stays; Done keeps the keyboard in the list', async ({ world }) => {
  const owner = await world.newUser();
  const other = await world.newUser();
  await owner.api.call('PATCH', '/me', { displayName: 'Alex' });
  await other.api.call('PATCH', '/me', { displayName: 'Anna' });
  const h = await world.household(owner);
  const { page } = await owner.open();
  const inv = await owner.api.post<{ token: string }>(`/households/${h.id}/invites`, { role: 'member' });
  await other.api.post(`/invites/${inv.token}/accept`);
  const people = await owner.api.get<{ userId: string; displayName: string }[]>(`/households/${h.id}/members`);
  const id = (n: string) => people.find((p) => p.displayName === n)!.userId;
  await page.goto('/');
  await world.chore(owner, h); // for anyone: nothing to filter yet
  await page.reload();
  await expect(page.getByRole('region', { name: 'Today' }).getByRole('listitem')).toHaveCount(1);
  await expect(page.getByRole('group', { name: 'Whose chores' })).toHaveCount(0);

  const a = await world.chore(owner, h, { name: uniq('A '), assignees: [id('Alex')] });
  const b = await world.chore(owner, h, { name: uniq('B '), assignees: [id('Alex')] });
  const both = await world.chore(owner, h, { name: uniq('Both '), assignees: [id('Alex'), id('Anna')] });
  await page.reload();
  const row = page.getByRole('listitem').filter({ hasText: both.name });
  await expect(row.locator('.avatar:visible')).toHaveText(['Al', 'An']);
  await page.getByRole('button', { name: 'Mine' }).click();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Mine' })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('region', { name: 'Today' }).getByRole('listitem')).toHaveCount(3);

  const buttons = page.getByRole('region', { name: 'Today' }).getByRole('button');
  const next = await buttons.nth(1).getAttribute('aria-label');
  await buttons.first().focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: next!, exact: true })).toBeFocused();
  expect([a.name, b.name, both.name].some((n) => next!.includes(n))).toBe(true);

  await page.getByRole('link', { name: both.name }).click();
  await expect(page.getByRole('region', { name: 'Chore details' })).toContainText('Alex, Anna');
});

test('an invite link can be copied without the clipboard API (plain http)', async ({ world, browserName }) => {
  test.skip(browserName !== 'chromium');
  const u = await world.newUser();
  await world.household(u);
  const { page } = await u.open();
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined });
    document.addEventListener('copy', () => (document.documentElement.dataset.copied = (document.activeElement as HTMLTextAreaElement).value));
  });
  await page.goto('/settings/household-people');
  await page.getByRole('button', { name: 'Create invite link' }).click();
  const link = await page.getByText(/\/invite\/\S+/).textContent();
  await page.getByRole('button', { name: 'Copy' }).click();
  await expect(page.getByText('Copied to clipboard.')).toBeVisible();
  await expect(page.locator('html')).toHaveAttribute('data-copied', link!);
});
