import { type Page } from '@playwright/test';
import { expect, headerItem, test, uniq, ymd } from './helpers';
/** Headless Chromium reports notifications as "denied"; a real browser starts at "default" (can ask). */
const askable = (page: Page) => page.addInitScript(() => Object.defineProperty(Notification, 'permission', { get: () => 'default' }));

/** Replaces subscribe with one that resolves a REAL-shaped PushSubscription (toJSON() includes expirationTime: null), as Chrome, Safari and Firefox do. */
async function stubRealSubscription(page: Page, endpoint: string): Promise<void> {
  await page.addInitScript((ep) => {
    const b64u = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    const auth = crypto.getRandomValues(new Uint8Array(16));
    let p256dh = new Uint8Array(65);
    const ready = crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, ['deriveBits']).then(async (k) => {
      p256dh = new Uint8Array(await crypto.subtle.exportKey('raw', k.publicKey)); // a real P-256 point, like the browser's
    });
    const sub = {
      endpoint: ep,
      expirationTime: null,
      options: {},
      toJSON: () => ({ endpoint: ep, expirationTime: null, keys: { p256dh: b64u(p256dh), auth: b64u(auth) } }),
      unsubscribe: async () => {
        current = null;
        return true;
      },
    };
    let current: typeof sub | null = null;
    (window as unknown as { __subscribed: number }).__subscribed = 0;
    Notification.requestPermission = async () => 'granted';
    PushManager.prototype.subscribe = async function (o?: PushSubscriptionOptionsInit) {
      if (!(o?.applicationServerKey instanceof Uint8Array) || o.applicationServerKey.length !== 65) throw new TypeError('bad applicationServerKey');
      (window as unknown as { __subscribed: number }).__subscribed++;
      await ready;
      current = sub;
      return sub as unknown as PushSubscription;
    };
    PushManager.prototype.getSubscription = async () => current as unknown as PushSubscription | null;
  }, endpoint);
}


type C = { id: string; name: string; dueDate: string };
const at = (iso: string, zone: string) => new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: zone }).format(new Date(iso));

for (const how of ['header', 'devices'] as const)
  test(`push after signing out through ${how}`, async ({ world }) => {
    const u = await world.newUser();
    await world.household(u);
    const { page } = await u.open();
    await askable(page);
    await stubRealSubscription(page, `https://fcm.googleapis.com/fcm/send/${uniq('v3')}:APA91bSignOutTest0123456789abcdefghijklmnopqrstuvwxyz`);
    await page.goto('/settings/notifications');
    const card = page.getByRole('region', { name: 'This device' });
    await card.getByRole('button', { name: 'Turn on reminders on this device' }).click();
    await expect(card.getByTestId('push-status')).toHaveText('On');
    if (how === 'header') await (await headerItem(page, 'button', 'Sign out')).click();
    else {
      // Client-side navigation: a reload would reset the stubbed subscription.
      await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
      await page.locator('a[href="/settings/security"]').first().click();
      const row = page.getByRole('region', { name: 'Devices' }).getByRole('listitem').filter({ hasText: 'This device' });
      await row.getByRole('button', { name: 'Sign out' }).click();
    }
    await expect(page).toHaveURL(/\/signin/);
    const again = await world.signIn(u.username, u.password);
    expect(await again.get<unknown[]>('/account/push-subscriptions')).toHaveLength(0);
  });

test('signing out this device under Devices says so when it fails', async ({ world }) => {
  const u = await world.newUser();
  await world.household(u);
  const { page } = await u.open();
  await page.goto('/settings/security');
  await page.route('**/api/v1/sessions/*', (r) => r.abort());
  const row = page.getByRole('region', { name: 'Devices' }).getByRole('listitem').filter({ hasText: 'This device' });
  await row.getByRole('button', { name: 'Sign out' }).click();
  await expect(page.getByRole('alert').filter({ hasText: /\S/ }).first()).toBeVisible();
  await expect(page).toHaveURL(/\/settings\/security/); // still signed in, and it shows
});

for (const where of ['/', '/calendar'])
  test(`double-click Done on ${where}`, async ({ world }) => {
    const u = await world.newUser();
    const h = await world.household(u);
    const c = await world.chore(u, h);
    const { page } = await u.open();
    await page.goto(where);
    await page.getByRole('button', { name: `Mark ${c.name} as done` }).dblclick();
    await expect(page.getByText(`Done: ${c.name}`).first()).toBeVisible();
    await page.waitForTimeout(1000);
    const hist = await u.api.get<{ items: unknown[] }>(`/households/${h.id}/chores/${c.id}/completions`);
    expect(hist.items).toHaveLength(1);
  });

for (const filter of [false, true]) test(`switch household, area filter used: ${filter}`, async ({ world }) => {
  const u = await world.newUser();
  const a = await world.household(u, uniq('A '), { areas: true });
  const b = await world.household(u, uniq('B '), { areas: true });
  const c = await world.chore(u, b);
  const { page } = await u.open();
  await page.goto('/');
  await page.locator('#hh-switch').selectOption(a.id);
  const areas = page.getByRole('group', { name: 'Filter by area' });
  await expect(areas).toBeVisible();
  if (filter) await areas.getByRole('button').nth(1).click();
  await page.locator('#hh-switch').selectOption(b.id);
  await expect(page.getByRole('link', { name: c.name })).toBeVisible();
});

for (const edit of [false, true])
  test(`unsaved ${edit ? 'edit' : 'new chore'} and a household switch`, async ({ world }) => {
    const u = await world.newUser();
    const a = await world.household(u, uniq('A '));
    const b = await world.household(u, uniq('B '));
    const c = await world.chore(u, a);
    const { page } = await u.open();
    await page.goto('/');
    await page.locator('#hh-switch').selectOption(a.id);
    await page.goto(edit ? `/chores/${c.id}/edit` : '/chores/new');
    const f = page.getByLabel('Name', { exact: true });
    await f.fill('Typed but not saved');
    await page.locator('#hh-switch').selectOption(b.id);
    await page.waitForTimeout(800);
    const asked = await page.getByRole('dialog', { name: 'Leave without saving?' }).isVisible();
    const kept = (await f.count()) > 0 && (await f.inputValue()) === 'Typed but not saved';
    expect({ asked, kept }).toEqual({ asked: true, kept: true });
    await expect(page.locator('#hh-switch')).toHaveValue(a.id);
    await page.getByRole('button', { name: 'Leave' }).click();
    await expect(page.locator('#hh-switch')).toHaveValue(b.id);
  });

test('Undo after leaving and coming back', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const c = await world.chore(u, h);
  const { page } = await u.open();
  await page.goto('/');
  await page.getByRole('button', { name: `Mark ${c.name} as done` }).click();
  await expect(page.getByText(`Done: ${c.name}`)).toBeVisible();
  await page.getByRole('link', { name: 'Calendar', exact: true }).click();
  await page.getByRole('link', { name: 'Home', exact: true }).click();
  await expect(page.getByRole('link', { name: c.name })).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByText(`Undone: ${c.name}`)).toBeVisible();
  const now = await u.api.get<C>(`/households/${h.id}/chores/${c.id}`);
  expect(now.dueDate).toBe(ymd(0)); // the server did undo it
  await expect(page.getByRole('link', { name: c.name })).toContainText('Today');
});

test('username there and back', async ({ world }) => {
  const u = await world.newUser();
  const { page } = await u.open();
  await page.goto('/settings/profile');
  const f = page.getByLabel('Username');
  const save = async (v: string) => {
    await f.fill(v);
    const r = page.waitForResponse((x) => x.url().endsWith('/api/v1/me') && x.request().method() === 'PATCH');
    await page.getByRole('button', { name: 'Save' }).click();
    expect((await r).status()).toBe(200);
  };
  await save(uniq('other'));
  await save(u.username);
  await expect(page.getByText('Saved.', { exact: true }).last()).toBeVisible();
  expect((await u.api.get<{ username: string }>('/me')).username).toBe(u.username);
});

for (const zone of ['Europe/Berlin', 'America/New_York'])
  test(`paused until, seen from ${zone}`, async ({ world }) => {
    const u = await world.newUser();
    const h = await world.household(u); // Europe/Berlin
    const c = await world.chore(u, h);
    await u.api.post(`/households/${h.id}/chores/${c.id}/pause`, { until: ymd(10) });
    const ctx = await world.newContext({ storageState: await u.api.storageState(), timezoneId: zone });
    const page = await ctx.newPage();
    await page.goto(`/chores/${c.id}`);
    await expect(page.getByText(/Paused until/).first()).toContainText(at(`${ymd(10)}T12:00:00Z`, 'UTC'));
  });

test('a chore someone else just completed is not completed again', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const c = await world.chore(u, h);
  const { page } = await u.open();
  await page.goto('/');
  const done = page.getByRole('button', { name: `Mark ${c.name} as done` });
  await expect(done).toBeVisible();
  await u.api.post(`/households/${h.id}/chores/${c.id}/complete`); // elsewhere, meanwhile
  await done.click();
  await expect(page.getByText('Someone changed this chore in the meantime')).toBeVisible();
  await expect(page.getByRole('link', { name: c.name })).not.toContainText('Today'); // the list is up to date
  const hist = await u.api.get<{ items: unknown[] }>(`/households/${h.id}/chores/${c.id}/completions`);
  expect(hist.items).toHaveLength(1);
});

test('undoing one chore while another is still being saved shows each once', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const [a, b] = [await world.chore(u, h), await world.chore(u, h)];
  const { page } = await u.open();
  const errors: Error[] = [];
  page.on('pageerror', (e) => errors.push(e));
  await page.goto('/');
  await page.getByRole('button', { name: `Mark ${a.name} as done` }).click();
  await expect(page.getByText(`Done: ${a.name}`)).toBeVisible();
  let release = () => {};
  const held = new Promise<void>((r) => (release = r));
  await page.route(`**/chores/${b.id}/complete`, async (r) => {
    const res = await r.fetch(); // done on the server, the answer is slow
    await held;
    await r.fulfill({ response: res });
  });
  await page.getByRole('button', { name: `Mark ${b.name} as done` }).click();
  const reloaded = page.waitForResponse((r) => r.url().endsWith(`/households/${h.id}/chores`));
  await page.getByRole('button', { name: 'Undo' }).first().click();
  await (await reloaded).finished();
  await page.waitForTimeout(200);
  release();
  await expect(page.getByText(`Done: ${b.name}`)).toBeVisible();
  await expect(page.getByRole('link', { name: a.name })).toHaveCount(1);
  await expect(page.getByRole('link', { name: b.name })).toHaveCount(1);
  await expect(page.getByRole('link', { name: b.name })).not.toContainText('Today');
  expect(errors).toEqual([]);
});

test('a reminder link opens the chore in its own household; switching there goes Home', async ({ world }) => {
  const u = await world.newUser();
  const a = await world.household(u, uniq('A '));
  const b = await world.household(u, uniq('B '));
  const c = await world.chore(u, b);
  const { page } = await u.open();
  await page.goto('/');
  await page.locator('#hh-switch').selectOption(a.id);
  await page.goto(`/chores/${c.id}?hh=${b.id}`);
  await expect(page.getByRole('heading', { level: 1, name: c.name })).toBeVisible();
  await expect(page.locator('#hh-switch')).toHaveValue(b.id);
  await expect(page).toHaveURL(new RegExp(`/chores/${c.id}$`));
  await page.locator('#hh-switch').selectOption(a.id);
  await expect(page).toHaveURL(/:\d+\/$/);
  await expect(page.locator('#hh-switch')).toHaveValue(a.id);
});

test('the editor names the household default as it is', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  await u.api.call('PATCH', `/households/${h.id}`, { defaultReminderPreset: '' });
  const { page } = await u.open();
  await page.goto('/chores/new');
  await expect(page.getByRole('button', { name: /Reminders:/ })).toContainText("No reminders, the household's default");
});

test('a chore with its own reminder time goes back to the household default', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  await u.api.call('PATCH', `/households/${h.id}`, { defaultReminderPreset: 'gentle' });
  const c = await world.chore(u, h, { reminderPreset: 'gentle', reminderTime: '18:30' });
  const { page } = await u.open();
  await page.goto(`/chores/${c.id}/edit`);
  await page.getByRole('button', { name: /Reminders:/ }).click();
  const sheet = page.getByRole('dialog', { name: 'Reminders' });
  await sheet.getByRole('radio', { name: /household's default|Household default/ }).check();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { level: 1, name: c.name })).toBeVisible();
  const now = await u.api.get<{ reminderPreset: string; reminderTime: string }>(`/households/${h.id}/chores/${c.id}`);
  expect(now.reminderPreset).toBe('');
  expect(now.reminderTime).toBe('09:00');
});

test('recovery codes stay on screen when the account has another language', async ({ world }) => {
  const u = await world.newUser();
  await u.api.call('PATCH', '/me', { locale: 'nl' });
  const session = { ...(await u.api.get<object>('/session')) };
  const context = await world.newContext();
  const page = await context.newPage();
  await page.route('**/account/email/verify/preview', (r) => r.fulfill({ json: { continueAs: u.username } }));
  await page.route('**/account/email/verify', async (r) => {
    await context.addCookies((await u.api.storageState()).cookies);
    await r.fulfill({ json: { verified: true, recoveryCodes: ['aaaa-1111', 'bbbb-2222'], session } });
  });
  await page.goto('/verify-email?token=x');
  await page.getByRole('button', { name: `Continue as ${u.username}` }).click();
  await expect(page.getByText('aaaa-1111')).toBeVisible();
  await page.waitForTimeout(500);
  await expect(page.getByText('aaaa-1111')).toBeVisible();
});

test('a one-off chore leaves Home when it is done', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const c = await world.chore(u, h, { kind: 'oneoff' });
  const { page } = await u.open();
  await page.goto('/');
  await page.getByRole('button', { name: `Mark ${c.name} as done` }).click();
  await expect(page.getByText(`Done: ${c.name}`)).toBeVisible();
  await page.waitForTimeout(300);
  await expect(page.getByRole('link', { name: c.name })).toHaveCount(0);
});

test('an answer from before an Undo does not come back on Home', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const c = await world.chore(u, h);
  const { page } = await u.open();
  await page.goto('/');
  await page.getByRole('button', { name: `Mark ${c.name} as done` }).click();
  await expect(page.getByText(`Done: ${c.name}`)).toBeVisible();
  await page.getByRole('link', { name: 'Calendar', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Calendar' })).toBeVisible();
  await page.waitForLoadState('networkidle');
  let release = () => {};
  const held = new Promise<void>((r) => (release = r));
  let first = true;
  await page.route(`**/households/${h.id}/chores`, async (r) => {
    if (!first) return r.continue();
    first = false;
    const res = await r.fetch();
    await held;
    await r.fulfill({ response: res });
  });
  await page.getByRole('link', { name: 'Home', exact: true }).click();
  await expect.poll(() => first).toBe(false);
  await page.waitForTimeout(200);
  await page.getByRole('button', { name: 'Undo' }).first().click();
  const row = page.getByRole('listitem').filter({ hasText: c.name });
  await expect(row).toContainText('Today');
  release();
  await page.waitForTimeout(500);
  await expect(row).toContainText('Today');
});

test('signing in opens the page asked for, also when the account has another language', async ({ world }) => {
  const u = await world.newUser();
  await u.api.call('PATCH', '/me', { locale: 'nl' });
  const page = await (await world.newContext()).newPage();
  await page.goto('/signin?next=%2Fcalendar');
  await page.getByLabel('Email or username').fill(u.username);
  await page.getByLabel('Password', { exact: true }).fill(u.password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.locator('html')).toHaveAttribute('lang', 'nl');
  await expect(page).toHaveURL(/\/calendar$/);
});

test('signing out without a connection says so', async ({ world }) => {
  const u = await world.newUser();
  await world.household(u);
  const { page } = await u.open();
  await page.goto('/');
  await page.route('**/api/v1/session', (r) => (r.request().method() === 'DELETE' ? r.abort() : r.continue()));
  await (await headerItem(page, 'button', 'Sign out')).click();
  await expect(page.getByText(/reach the server|connection|network/i).first()).toBeVisible();
  await expect(page).not.toHaveURL(/signin/);
});

test('trying another weekday and going back leaves the due date alone', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const day = (iso: string) => ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA'][new Date(`${iso}T12:00:00Z`).getUTCDay()];
  const due = ymd(-3); // overdue
  const c = await world.chore(u, h, { schedule: { type: 'rrule', rrule: `FREQ=WEEKLY;BYDAY=${day(due)}`, anchor: 'from_scheduled', firstDue: due } });
  const { page } = await u.open();
  await page.goto(`/chores/${c.id}/edit`);
  await page.getByRole('button', { name: /Repeat:/ }).click();
  const other = new Intl.DateTimeFormat('en-US', { weekday: 'long', timeZone: 'UTC' }).format(new Date(`${ymd(-1)}T12:00:00Z`));
  const toggle = page.getByRole('dialog').getByRole('button', { name: other });
  await toggle.click();
  await toggle.click();
  await page.keyboard.press('Escape');
  await page.getByLabel('Name', { exact: true }).fill('Renamed');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Renamed' })).toBeVisible();
  const now = await u.api.get<{ dueDate: string; schedule: { firstDue: string } }>(`/households/${h.id}/chores/${c.id}`);
  expect([now.dueDate, now.schedule.firstDue]).toEqual([due, due]);
});

test('a screen that cannot be loaded offers to reload', async ({ world }) => {
  const u = await world.newUser();
  await world.household(u);
  const { page } = await u.open();
  await page.goto('/');
  await page.waitForLoadState('networkidle');
  await page.route('**/assets/calendar-*.js', (r) => r.abort());
  await page.getByRole('link', { name: 'Calendar', exact: true }).click();
  const again = page.getByRole('button', { name: 'Reload the page' });
  await expect(again).toBeVisible();
  await page.unroute('**/assets/calendar-*.js');
  await again.click();
  await expect(page.getByRole('heading', { level: 1, name: 'Calendar' })).toBeVisible();
});

test("today on Home is the person's own", async ({ world }) => {
  const u = await world.newUser();
  await u.api.post('/households', { name: 'Far', timezone: 'Pacific/Pago_Pago' });
  await u.api.call('PATCH', '/me', { timeZone: 'Pacific/Kiritimati' }); // 25 hours ahead: never the same day
  const { page } = await u.open();
  await page.goto('/');
  const own = new Intl.DateTimeFormat('en-US', { dateStyle: 'full', timeZone: 'Pacific/Kiritimati' }).format(new Date());
  await expect(page.getByText(own.split(',')[0]!, { exact: false }).first()).toBeVisible();
});

test('a reminder link opened while signed out ends at its chore, in its own household', async ({ world }) => {
  const u = await world.newUser();
  const a = await world.household(u, uniq('A '));
  const b = await world.household(u, uniq('B '));
  const c = await world.chore(u, b);
  const { context, page } = await u.open();
  await page.goto('/');
  await page.locator('#hh-switch').selectOption(a.id); // the one looked at last
  await context.clearCookies();
  await page.goto(`/chores/${c.id}?hh=${b.id}`);
  await expect(page).toHaveURL(/\/signin\?next=/);
  await page.getByLabel('Email or username').fill(u.username);
  await page.getByLabel('Password', { exact: true }).fill(u.password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: c.name })).toBeVisible();
  await expect(page.locator('#hh-switch')).toHaveValue(b.id);
});

test('a session that ended elsewhere leads to the sign-in page and back', async ({ world }) => {
  const u = await world.newUser();
  await world.household(u);
  const { context, page } = await u.open();
  await page.goto('/');
  await expect(page.locator('#hh-switch, h1').first()).toBeVisible();
  await context.clearCookies();
  await page.getByRole('link', { name: 'Calendar', exact: true }).click();
  await expect(page).toHaveURL(/\/signin\?next=%2Fcalendar/);
  await page.getByLabel('Email or username').fill(u.username);
  await page.getByLabel('Password', { exact: true }).fill(u.password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page).toHaveURL(/\/calendar$/);
});

test('changing a repeating chore to Once shows and keeps its current due date', async ({ world }) => {
  const u = await world.newUser();
  const h = await world.household(u);
  const c = await world.chore(u, h, { schedule: { type: 'interval', interval: { every: 1, unit: 'week' }, anchor: 'from_scheduled', firstDue: ymd(0) } });
  await u.api.post(`/households/${h.id}/chores/${c.id}/complete`);
  const { page } = await u.open();
  await page.goto(`/chores/${c.id}/edit`);
  await page.getByRole('button', { name: /Repeat:/ }).click();
  await page.getByRole('dialog').getByText('Once', { exact: true }).click();
  await expect(page.getByRole('dialog').locator('input[type=date]')).toHaveValue(ymd(7));
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { level: 1, name: c.name })).toBeVisible();
  const now = await u.api.get<{ dueDate: string }>(`/households/${h.id}/chores/${c.id}`);
  expect(now.dueDate).toBe(ymd(7));
});

for (const edit of [false, true])
  test(`a session that ended keeps the unsaved ${edit ? 'edit' : 'new chore'}`, async ({ world }) => {
    const u = await world.newUser();
    const h = await world.household(u);
    const c = await world.chore(u, h);
    const { context, page } = await u.open();
    await page.goto(edit ? `/chores/${c.id}/edit` : '/chores/new');
    const f = page.getByLabel('Name', { exact: true });
    await f.fill('Typed but not saved');
    await context.clearCookies();
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Sign in again in another tab').first()).toBeVisible();
    await expect(f).toHaveValue('Typed but not saved');
    const tab = await context.newPage();
    await tab.goto('/signin');
    await tab.getByLabel('Email or username').fill(u.username);
    await tab.getByLabel('Password', { exact: true }).fill(u.password);
    await tab.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(tab).toHaveURL(/:\d+\/$/);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Typed but not saved' })).toBeVisible();
  });

for (const how of ['header', 'devices'] as const)
  test(`signing out through ${how} after the session ended does not start single sign-on`, async ({ world }) => {
    const u = await world.newUser();
    await world.household(u);
    const { context, page } = await u.open();
    await page.route('**/api/v1/instance', async (r) => {
      const res = await r.fetch();
      await r.fulfill({ response: res, json: { ...((await res.json()) as object), sso: { name: 'SSO', auto: true, button: {} } } });
    });
    let started = 0;
    await page.route('**/api/v1/auth/oidc/start**', (r) => {
      started++;
      return r.fulfill({ body: 'provider' });
    });
    await askable(page);
    await stubRealSubscription(page, `https://fcm.googleapis.com/fcm/send/${uniq('v3')}:APA91bSignOutTest0123456789abcdefghijklmnopqrstuvwxyz`);
    await page.goto('/settings/notifications');
    const card = page.getByRole('region', { name: 'This device' });
    await card.getByRole('button', { name: 'Turn on reminders on this device' }).click();
    await expect(card.getByTestId('push-status')).toHaveText('On');
    await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
    await page.locator('a[href="/settings/security"]').first().click();
    const row = page.getByRole('region', { name: 'Devices' }).getByRole('listitem').filter({ hasText: 'This device' });
    await expect(row).toBeVisible();
    await page.waitForLoadState('networkidle');
    await context.clearCookies();
    if (how === 'header') await (await headerItem(page, 'button', 'Sign out')).click();
    else await row.getByRole('button', { name: 'Sign out' }).click();
    await expect(page).toHaveURL(/\/signin\?auto=0$/);
    await page.waitForTimeout(500);
    expect(started).toBe(0);
  });
