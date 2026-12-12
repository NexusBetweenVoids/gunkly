<script lang="ts">
  import { onMount } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { failure } from '../lib/errors';
  import { t } from '../lib/i18n';
  import { app } from '../lib/session.svelte';
  import { toast } from '../lib/toast.svelte';
  import Alert from './Alert.svelte';
  import Button from './Button.svelte';

  // Asked once after a password or passkey sign-in, when single sign-on was tried first and no account
  // was linked to it. It names the provider account: on a shared computer it can be someone else's.
  let { account, ondone }: { account: string; ondone: (linked: boolean) => void | Promise<void> } = $props();
  const name = $derived(app.instance.sso?.name || t('ssoOffer.generic'));
  let heading = $state<HTMLElement>();
  let busy = $state(false);
  let err = $state('');
  let over = $state(false); // the offer is gone (expired, or linked elsewhere): only carrying on is left
  onMount(() => heading?.focus());

  async function accept(): Promise<void> {
    busy = true;
    err = '';
    try {
      await api<void>('POST', '/account/sso/offer');
    } catch (x) {
      err = failure(x).message;
      over = x instanceof ApiError && x.status === 409;
      busy = false;
      return;
    }
    toast(t('ssoOffer.done', { name }));
    await ondone(true);
  }

  async function decline(): Promise<void> {
    busy = true;
    if (!over) await api<void>('DELETE', '/account/sso/offer').catch(() => {}); // it expires by itself anyway
    await ondone(false);
  }
</script>

<section class="card narrow stack" aria-labelledby="sso-offer">
  <h1 id="sso-offer" tabindex="-1" bind:this={heading}>{t('ssoOffer.title', { name })}</h1>
  <p>{t('ssoOffer.body', { name })}</p>
  <p class="who"><span class="muted">{t('ssoOffer.account', { name })}</span> <strong><bdi>{account}</bdi></strong></p>
  <p>{t('ssoOffer.yours')}</p>
  <div aria-live="polite"><Alert message={err} /></div>
  {#if !over}<Button {busy} onclick={accept}>{t('ssoOffer.yes')}</Button>{/if}
  <Button variant="quiet" disabled={busy} onclick={decline}>{over ? t('ssoOffer.continue') : t('ssoOffer.no')}</Button>
  <p class="muted hint">{t('ssoOffer.later')}</p>
</section>

<style>
  .who {
    padding: 12px 16px;
    border-radius: var(--radius);
    background: var(--bg);
    overflow-wrap: anywhere;
  }
</style>
