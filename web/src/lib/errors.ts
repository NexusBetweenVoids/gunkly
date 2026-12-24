import { tick } from 'svelte';
import { ApiError } from './api';
import { has, t, type Key } from './i18n';

// API error code -> translated message (err.<code>, or an alias). Unknown codes fall back to err.unknown.
const ALIAS: Record<string, string> = { invalid_json: 'invalid', not_ready: 'internal' };

function wait(seconds: number): string {
  const nf = (unit: string, n: number) =>
    new Intl.NumberFormat(undefined, { style: 'unit', unit, unitDisplay: 'long' }).format(n);
  if (seconds <= 0) return t('err.soon');
  return seconds >= 90 ? nf('minute', Math.ceil(seconds / 60)) : nf('second', seconds);
}

export type Failure = { code: string; message: string; field?: string };

/** The account form field a failure is about, '' when it is not about one of them. */
export function fieldOf(f: Failure): string {
  if (/^password_(too_short|too_long|invalid)$/.test(f.code)) return 'password';
  if (f.code === 'username_taken') return 'username';
  return f.code === 'invalid' && ['displayName', 'username', 'email'].includes(f.field ?? '') ? f.field! : '';
}

/** After a refused form: put the cursor in the field that was marked, so its message is also read out. */
export const focusInvalid = (form: HTMLElement): unknown =>
  tick().then(() => form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus());

/** Translated message for any thrown value; empty for a cancelled step-up. */
export function failure(e: unknown): Failure {
  if (!(e instanceof ApiError)) return { code: 'unknown', message: t('err.unknown') };
  if (e.code === 'cancelled') return { code: e.code, message: '' };
  if (e.status === 429) return { code: 'rate_limited', message: t('err.rate_limited', { wait: wait(e.retryAfter) }) };
  const k = `err.${ALIAS[e.code] ?? e.code}`;
  // A reason can make the message specific (err.limit_reached.active_invites); else the code's own.
  const of = e.code === 'invalid' ? e.path : e.reason; // err.invalid.username: which field
  const specific = of ? `${k}.${of}` : '';
  return { code: e.code, field: e.path, message: t(specific && has(specific) ? (specific as Key) : has(k) ? (k as Key) : 'err.unknown') };
}
