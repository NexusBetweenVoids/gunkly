<script lang="ts">
  import { t } from '../lib/i18n';
  import { keepFocus } from '../lib/page';
  import { dismiss, toasts } from '../lib/toast.svelte';

  function close(id: number, run?: () => void): void {
    dismiss(id);
    keepFocus();
    run?.();
  }
</script>

<div class="toasts" role="status" aria-live="polite">
  {#each toasts as x (x.id)}
    <p class="toast">
      <span>{x.text}</span>
      {#if x.action}
        {const run = $derived(x.action.run)}
        <button type="button" class="toast-action" onclick={() => close(x.id, run)}>{x.action.label}</button>
      {/if}
      <button type="button" class="toast-action toast-close" aria-label={t('common.dismiss')} onclick={() => close(x.id)}><span aria-hidden="true">&times;</span></button>
    </p>
  {/each}
</div>
