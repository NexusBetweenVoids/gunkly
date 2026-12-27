import { api } from './api';
import { failure } from './errors';
import { t } from './i18n';
import { toast, undone } from './toast.svelte';
import type { Chore } from './types';

/**
 * Mark a chore done from a list (Home, Calendar) and offer Undo in a toast.
 * Returns the updated chore; `fail` gets the message when the Undo fails. A
 * failed completion throws. The list on screen loads again after an Undo, also
 * when it is another one by then, and when the chore had moved on already.
 */
export async function completeChore(
  base: string,
  c: Chore,
  fail: (message: string) => void,
): Promise<Chore> {
  const r = await api<{ completion: { id: string }; chore: Chore }>('POST', `${base}/chores/${c.id}/complete`, { occurrence: c.occurrence }).catch((x) => {
    if (failure(x).code === 'chore_changed') undone.count++;
    throw x;
  });
  toast(t('home.completed', { name: c.name }), {
    label: t('common.undo'),
    run: async () => {
      try {
        await api<Chore>('POST', `${base}/chores/${c.id}/completions/${r.completion.id}/revert`);
        undone.count++;
        toast(t('home.undone', { name: c.name }));
      } catch (x) {
        fail(failure(x).message);
      }
    },
  });
  return r.chore;
}
