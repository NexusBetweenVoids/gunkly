export type Toast = { id: number; text: string; action?: { label: string; run: () => void } };
export const toasts = $state<Toast[]>([]);
/** Counted up when a chore on screen may be out of date (undone from a message, changed by someone else): the lists read it, to load again. */
export const undone = $state({ count: 0 });
let next = 0;

/** Show a message; with `action` (e.g. Undo) it stays for 10 s instead of 5. A plain message goes when the next one comes, and two show at most, so they never cover the page. */
export function toast(text: string, action?: Toast['action']): void {
  const id = ++next;
  const offers = toasts.filter((x) => x.action).slice(-1);
  toasts.splice(0, toasts.length, ...offers, { id, text, action });
  setTimeout(() => dismiss(id), action ? 10000 : 5000);
}

export function dismiss(id: number): void {
  const i = toasts.findIndex((x) => x.id === id);
  if (i >= 0) toasts.splice(i, 1);
}
