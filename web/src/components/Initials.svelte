<script lang="ts">
  import { initials } from '../lib/dates';

  // `among`: everyone in the household, to tell people with the same initials apart.
  let { names, among = [] }: { names: string[]; among?: string[] } = $props();
</script>

{#if names.length}
  <span class="avatars" title={names.join(', ')}>
    {#each names.slice(0, 3) as n, i (i)}<span class="avatar" aria-hidden="true">{initials(n, among)}</span>{/each}
    {#if names.length > 3}<span class="avatar" aria-hidden="true">+{names.length - 3}</span>{/if}
    <span class="visually-hidden">{names.join(', ')}</span>
  </span>
{/if}
