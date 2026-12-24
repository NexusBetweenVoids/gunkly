import { api } from './api';
import { failure } from './errors';
import { t } from './i18n';

// Web Push for this browser, shared by the Home prompt and Account, Notifications.
// Always imported lazily (never from the entry chunk).

type Sub = { id: string; endpointHash: string };

export const secure = (): boolean => window.isSecureContext;
export const pushSupported = (): boolean => secure() && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

/** iPhone/iPad in a Safari tab: push only works once the site is on the Home Screen. */
export function iosNeedsHomeScreen(): boolean {
  const ios = /iP(hone|ad|od)/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const standalone = (navigator as Navigator & { standalone?: boolean }).standalone === true || matchMedia('(display-mode: standalone)').matches;
  return ios && !standalone;
}

const browserSub = async () => (await navigator.serviceWorker.ready).pushManager.getSubscription();

/** The id of this browser's subscription on the server, '' = none. */
export async function deviceSubscription(): Promise<string> {
  const mine = await browserSub();
  if (!mine) return '';
  const h = [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(mine.endpoint)))].map((b) => b.toString(16).padStart(2, '0')).join('');
  return (await api<Sub[]>('GET', '/account/push-subscriptions')).find((s) => s.endpointHash === h)?.id ?? '';
}

/**
 * Asks for permission (the browser prompt) and registers this device.
 * Must be called straight from a tap: iOS only shows the prompt while the tap's
 * user activation is alive, so the permission request comes before any await.
 */
export async function enablePush(): Promise<void> {
  const permission = Notification.permission === 'default' ? await Notification.requestPermission() : Notification.permission;
  if (permission !== 'granted') throw new DOMException('notifications not allowed', 'NotAllowedError');
  const { publicKey } = await api<{ publicKey: string }>('GET', '/push/vapid-public-key');
  const key = Uint8Array.from(atob(publicKey.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0));
  const reg = await navigator.serviceWorker.ready;
  let old = await reg.pushManager.getSubscription();
  // One made for another server key (Gunkly was installed anew at this address) never gets a message.
  const oldKey = old?.options.applicationServerKey;
  if (oldKey && String(new Uint8Array(oldKey)) !== String(key)) {
    await old?.unsubscribe();
    old = null;
  }
  const sub = old ?? (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key }));
  const { endpoint, keys } = sub.toJSON();
  await api('POST', '/account/push-subscriptions', { endpoint, keys });
}

export async function disablePush(id: string): Promise<void> {
  await api('DELETE', `/account/push-subscriptions/${id}`);
  await (await browserSub())?.unsubscribe();
}

/** Signing out: remove this browser's subscription from the account and the browser. */
export async function pushOffOnThisDevice(): Promise<void> {
  // getRegistration answers at once (serviceWorker.ready waits forever without a worker).
  const sub = await (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription();
  if (!sub) return;
  const id = await deviceSubscription();
  if (id) await api('DELETE', `/account/push-subscriptions/${id}`);
  await sub.unsubscribe();
}

/** A message for a failed enable/disable. */
export const pushError = (x: unknown): string =>
  x instanceof DOMException ? t(Notification.permission === 'denied' ? 'push.denied' : 'push.failed') : failure(x).message;
