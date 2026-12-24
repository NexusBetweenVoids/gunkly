<script lang="ts">
  import { addDays, fmt, householdToday } from '../lib/dates';
  import { t } from '../lib/i18n';
  import Button from './Button.svelte';
  import Dialog from './Dialog.svelte';
  import Field from './Field.svelte';

  let {
    open,
    title,
    label,
    minOffset = 0,
    due,
    confirmLabel,
    alt,
    busy = false,
    onconfirm,
    oncancel,
  }: {
    open: boolean;
    title: string;
    label: string;
    minOffset?: number;
    /** The chore's due date: offers a day and a week after it (or after today) as buttons. */
    due?: string;
    confirmLabel: string;
    alt?: { label: string; run: () => void };
    busy?: boolean;
    onconfirm: (date: string) => void;
    oncancel: () => void;
  } = $props();
  const min = $derived(addDays(householdToday(), minOffset));
  const start = $derived(due && due > householdToday() ? due : householdToday());
  const quick = $derived(due === undefined ? [] : [1, 7].map((n) => addDays(start, n)));
  const dayName = (d: string) => (d === addDays(householdToday(), 1) ? t('due.tomorrow') : fmt(d, { weekday: 'short', day: 'numeric', month: 'short' }));
  let date = $state('');
  $effect(() => {
    if (open) date = addDays(start, Math.max(minOffset, 1));
  });
</script>

<Dialog {open} {title} onclose={oncancel}>
  <form class="stack" onsubmit={(e) => { e.preventDefault(); onconfirm(date); }}>
    {#if quick.length}
      <div class="row">
        {#each quick as d (d)}<Button variant="quiet" {busy} onclick={() => onconfirm(d)}>{dayName(d)}</Button>{/each}
      </div>
    {/if}
    <Field {label} type="date" bind:value={date} {min} required />
    <div class="row">
      <Button type="submit" {busy}>{confirmLabel}</Button>
      {#if alt}<Button variant="quiet" onclick={alt.run}>{alt.label}</Button>{/if}
      <Button variant="quiet" onclick={oncancel}>{t('common.cancel')}</Button>
    </div>
  </form>
</Dialog>
