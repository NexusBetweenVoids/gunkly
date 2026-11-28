import { expect, test } from './helpers';

test('Mine shows only chores assigned to you; the switch appears once someone else is in the household', async ({ world }) => {
  const owner = await world.newUser();
  const other = await world.newUser();
  const h = await world.household(owner);
  const open = await world.chore(owner, h); // unassigned
  const { page } = await owner.open();
  const toggle = page.getByRole('group', { name: 'Whose chores' });

  await page.goto('/');
  await expect(page.getByRole('link', { name: open.name })).toBeVisible();
  await expect(toggle).toHaveCount(0); // alone: every chore is yours anyway

  const inv = await owner.api.post<{ token: string }>(`/households/${h.id}/invites`, { role: 'member' });
  await other.api.post(`/invites/${inv.token}/accept`);
  const members = await owner.api.get<{ userId: string; displayName: string }[]>(`/households/${h.id}/members`);
  const ownerId = members.find((m) => m.displayName === owner.displayName)!.userId;
  const otherId = members.find((m) => m.displayName === other.displayName)!.userId;
  const mine = await world.chore(owner, h, { assignees: [ownerId] });
  const theirs = await world.chore(owner, h, { assignees: [otherId] });
  await page.reload();
  await expect(toggle).toBeVisible();
  await toggle.getByRole('button', { name: 'Mine' }).click();
  await expect(page.getByRole('link', { name: mine.name })).toBeVisible();
  await expect(page.getByRole('link', { name: theirs.name })).toHaveCount(0);
  await expect(page.getByRole('link', { name: open.name })).toHaveCount(0); // unassigned is not "mine"

  // Archived keeps the switch (and Mine) in place; back on the active list Mine still applies.
  await page.getByRole('button', { name: 'Show archived chores' }).click();
  await expect(page.getByText('No archived chores.')).toBeVisible();
  await expect(toggle.getByRole('button', { name: 'Mine' })).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('button', { name: 'Back to current chores' }).click();
  await expect(page.getByRole('link', { name: mine.name })).toBeVisible();
  await expect(toggle.getByRole('button', { name: 'Mine' })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('link', { name: theirs.name })).toHaveCount(0);

  await toggle.getByRole('button', { name: 'Everyone' }).click();
  await expect(page.getByRole('link', { name: theirs.name })).toBeVisible();
  await expect(page.getByRole('link', { name: open.name })).toBeVisible();
});
