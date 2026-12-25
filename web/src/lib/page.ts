import { fromAction, type Attachment } from 'svelte/attachments';
import { t } from './i18n';
import { nav } from './router.svelte';

const lost = (): boolean => !document.activeElement || document.activeElement === document.body;

/**
 * For a screen's h1: names the browser tab after it and, once per navigation, moves focus there,
 * so keyboard and screen reader users start at the new page instead of at the top of the document.
 */
function titleAction(el: HTMLElement, text: string): { update: (text: string) => void } {
  el.tabIndex = -1;
  const update = (v: string): void => {
    document.title = `${v} · ${t('app.name')}`;
    if (!nav.moved || !el.getClientRects().length) return; // not shown at this width
    nav.moved = false;
    el.focus({ preventScroll: true });
  };
  update(text);
  return { update };
}

/** `{@attach pageTitle(() => title)}` on a page's h1. */
export const pageTitle = (text: () => string): Attachment<HTMLElement> => fromAction(titleAction, text);

/** After the focused control has gone from the page: go on at `next`, or at the page's title. */
export function keepFocus(next?: HTMLElement | null): void {
  setTimeout(() => {
    if (!lost()) return;
    if (next?.isConnected) next.focus({ preventScroll: true });
    if (lost()) [...document.querySelectorAll('h1')].find((h) => h.getClientRects().length)?.focus({ preventScroll: true });
  });
}
