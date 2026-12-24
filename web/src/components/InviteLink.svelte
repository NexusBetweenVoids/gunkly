<script lang="ts">
  import { copyText } from '../lib/clip';
  import { t } from '../lib/i18n';
  import Button from './Button.svelte';

  // A new invite link, shown once: share it (phones; browsers only offer that over https) or copy it.
  let { link, household }: { link: string; household: string } = $props();
  const canShare = 'share' in navigator;
  async function share(): Promise<void> {
    try {
      await navigator.share({ title: t('welcome.shareTitle'), text: t('welcome.shareText', { household }), url: link });
    } catch {
      // dismissed or unavailable: the copy button stays
    }
  }
</script>

<p class="mono link">{link}</p>
<p class="hint">{t('invite.linkOnce')}</p>
<div class="actions">
  {#if canShare}<Button onclick={share}>{t('welcome.share')}</Button>{/if}
  <Button variant={canShare ? 'quiet' : 'primary'} onclick={() => copyText(link)}>{t('common.copy')}</Button>
</div>

<style>
  .link {
    margin: 0;
    padding: 10px 12px;
    border-radius: var(--radius);
    background: var(--surface-2);
  }
</style>
