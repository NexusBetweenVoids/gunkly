import { t } from './i18n';
import { toast } from './toast.svelte';

// Over plain http browsers have no navigator.clipboard; the older command still works from a tap.
function copyOld(text: string): boolean {
  const back = document.activeElement;
  const el = document.createElement('textarea');
  el.value = text;
  el.readOnly = true;
  el.className = 'visually-hidden';
  // An open dialog makes everything outside it unselectable.
  ([...document.querySelectorAll('dialog[open]')].pop() ?? document.body).append(el);
  el.select();
  const ok = document.execCommand('copy');
  el.remove();
  if (back instanceof HTMLElement) back.focus({ preventScroll: true });
  return ok;
}

export async function copyText(text: string): Promise<void> {
  let ok = false;
  try {
    if (navigator.clipboard) await navigator.clipboard.writeText(text);
    ok = !!navigator.clipboard || copyOld(text);
  } catch {
    ok = copyOld(text);
  }
  toast(t(ok ? 'common.copied' : 'common.copyFailed'));
}
