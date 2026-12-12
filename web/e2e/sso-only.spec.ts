import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { idpFile, ssoOnlyFile } from './global-setup';
import { Api, axe, expect, PASSWORD, signOut, test } from './helpers';

// Single sign-on as the only way in, automatic sign-in and the styled button, on a server of their own.
const { url: base, setupCode, bin, env } = JSON.parse(readFileSync(ssoOnlyFile, 'utf8')) as {
  url: string;
  setupCode: string;
  bin: string;
  env: Record<string, string>;
};

const LOGO = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><circle cx="5" cy="5" r="5" fill="#ffcc00"/></svg>';
const button = (page: Page) => page.getByRole('link', { name: 'Log in at home' });

test('only single sign-on, automatic sign-in and the way back', async ({ page, browser }) => {
  test.setTimeout(90_000);
  const as = (claims: Record<string, unknown>) => page.request.post(`${readFileSync(idpFile, 'utf8')}/_next`, { data: claims });
  await as({ sub: 'root', preferred_username: 'root' });

  await page.goto(`${base}/setup`);
  await page.getByLabel('Setup code').fill(setupCode);
  await page.getByLabel('Display name').fill('Root');
  await page.getByLabel('Username', { exact: true }).fill('root');
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Create administrator account' }).click();
  await expect(page).toHaveURL(`${base}/setup/guide`);
  const api = new Api(await browser.newContext({ baseURL: base, storageState: await page.context().storageState() }).then((c) => c.request));
  const home = await api.post<{ id: string }>('/households', { name: 'Home', timezone: 'Europe/Berlin' });
  const invite = await api.post<{ url?: string; token?: string }>(`/households/${home.id}/invites`, { role: 'member' });
  const token = invite.token ?? invite.url!.split('/').pop()!;

  // Not before the admin's own account is linked.
  await page.goto(`${base}/admin/signin`);
  const card = page.getByRole('group', { name: 'Only allow single sign-on' });
  await card.getByRole('button', { name: 'Only allow single sign-on' }).click();
  const ask = page.getByRole('dialog', { name: 'Only allow single sign-on?' });
  await expect(ask.getByText('Accounts not linked to single sign-on: 1.')).toBeVisible();
  await expect(ask.getByText('gunkly admin allow-password-login')).toBeVisible();
  await axe(page, 'question before only allowing single sign-on');
  await ask.getByRole('button', { name: 'Only allow single sign-on' }).click();
  const confirm = page.getByRole('dialog', { name: "Confirm it's you" });
  await confirm.getByLabel('Password').fill(PASSWORD);
  await confirm.getByRole('button', { name: 'Confirm' }).click();
  await expect(card.getByRole('alert')).toContainText('Link your own account');

  await page.goto(`${base}/settings/security`);
  await page.getByRole('region', { name: 'Single sign-on' }).getByRole('button', { name: 'Link', exact: true }).click();
  await expect(page.getByText('Single sign-on linked.')).toBeVisible();

  // The button: text, colours, logo (an SVG becomes a PNG in the browser).
  await page.goto(`${base}/admin/signin`);
  const look = page.getByRole('group', { name: 'Single sign-on button' });
  await look.getByLabel('Button text').fill('Log in at home');
  const light = look.getByRole('group', { name: 'Colours, light theme' });
  await light.getByLabel('Background', { exact: true }).fill('#eeeeee');
  await light.getByLabel('Text', { exact: true }).fill('#ffffff');
  await expect(look.getByText('Light theme: the text is hard to read')).toBeVisible();
  await light.getByLabel('Background', { exact: true }).fill('#5b2a86');
  await expect(look.getByText('hard to read')).toHaveCount(0);
  await look.locator('input[type=file]').setInputFiles({ name: 'logo.svg', mimeType: 'image/svg+xml', buffer: Buffer.from(LOGO) });
  await expect(look.getByRole('button', { name: 'Remove the logo' })).toBeVisible();
  await look.getByLabel('Show it above the password form').check();
  await page.getByLabel('Sign in automatically').check();
  await axe(page, 'single sign-on settings');
  await page.locator('form', { has: look }).getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved', { exact: false }).first()).toBeVisible();

  // Now it can be the only way in.
  await card.getByRole('button', { name: 'Only allow single sign-on' }).click();
  await expect(ask.getByText('Every account is linked')).toBeVisible();
  await ask.getByRole('button', { name: 'Only allow single sign-on' }).click();
  await expect(page.getByTestId('sso-only')).toHaveText('On');

  // Signing out shows the sign-in page (it would otherwise sign right back in), with one button.
  await signOut(page);
  await expect(page).toHaveURL(`${base}/signin?auto=0`);
  await expect(button(page)).toBeVisible();
  await expect(page.getByLabel('Password', { exact: true })).toHaveCount(0);
  await expect(button(page)).toHaveCSS('background-color', 'rgb(91, 42, 134)');
  expect(await button(page).locator('img').evaluate((i: HTMLImageElement) => i.decode().then(() => i.naturalWidth))).toBeGreaterThan(20);
  await axe(page, 'sign-in page with only single sign-on');

  // An error shows the page too, instead of going round in circles.
  await page.goto(`${base}/signin?sso=failed`);
  await expect(page.getByRole('alert')).toBeVisible();

  // An invited person is sent to the provider and comes back to the invitation.
  await page.goto(`${base}/invite/${token}`);
  await expect(page.getByLabel('Password', { exact: true })).toHaveCount(0);
  await expect(button(page)).toHaveAttribute('href', new RegExp(`next=%2Finvite%2F`));

  // Any other visit signs in without showing the page, and ends where it was going.
  await page.goto(`${base}/settings/profile`);
  await expect(page.getByLabel('Display name')).toHaveValue('Root');
  await expect(page).toHaveURL(`${base}/settings/profile`);

  // Cookies that do not stick: the second round stops at the sign-in page.
  await page.context().clearCookies();
  await page.goto(`${base}/settings/profile`);
  await expect(button(page)).toBeVisible();

  // Locked out: the command brings the password back, without a restart.
  const said = execFileSync(bin, ['admin', 'allow-password-login'], { env, encoding: 'utf8' });
  expect(said).toContain('allowed again');
  await page.goto(`${base}/signin?auto=0`);
  const above = (await button(page).boundingBox())!;
  expect(above.y).toBeLessThan((await page.getByLabel('Password', { exact: true }).boundingBox())!.y);
  await axe(page, 'sign-in page with the button above the form');
  await page.getByLabel('Email or username').fill('root');
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page).toHaveURL(`${base}/`);
  await page.goto(`${base}/admin/signin`);
  await expect(page.getByTestId('sso-only')).toHaveText('Off');
});
