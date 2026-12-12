<script lang="ts">
  // Single sign-on as the only way to sign in. Switching it on first shows who could no longer sign in;
  // the server only accepts it after this admin's own recent sign-in through the provider.
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Dialog from '../../components/Dialog.svelte';
  import { api } from '../../lib/api';
  import { failure } from '../../lib/errors';
  import { t } from '../../lib/i18n';
  import { withStepUp } from '../../lib/stepup.svelte';
  import { toast } from '../../lib/toast.svelte';

  let { only, override, creates, onchange }: { only: boolean; override: boolean; creates: boolean; onchange: () => Promise<void> } = $props();

  type Unlinked = { count: number; users: { username: string; displayName: string; isAdmin: boolean }[] };
  let who = $state.raw<Unlinked | null>(null); // set: the question is open
  let busy = $state(false);
  let err = $state({ code: '', message: '' });

  async function run(fn: () => Promise<void>): Promise<void> {
    busy = true;
    err = { code: '', message: '' };
    try {
      await fn();
    } catch (x) {
      err = failure(x);
      who = null;
    } finally {
      busy = false;
    }
  }

  const ask = () => run(async () => void (who = await api<Unlinked>('GET', '/admin/sso/unlinked')));
  const set = (ssoOnly: boolean) =>
    run(async () => {
      await withStepUp(() => api('PATCH', '/admin/settings', { ssoOnly }));
      who = null;
      toast(t('common.saved'));
      await onchange();
    });
  // Signing in at the provider now is the proof the server asks for; it comes back to this page.
  const prove = () => run(async () => location.assign((await api<{ url: string }>('POST', '/session/step-up/sso', { next: '/admin/signin' })).url));
</script>

<div class="stack-sm" role="group" aria-labelledby="sso-only">
  <h3 id="sso-only">{t('ssoOnly.title')} <span class="badge" data-testid="sso-only">{only && !override ? t('admin.ssoOn') : t('admin.ssoOff')}</span></h3>
  <p class="hint">{t('ssoOnly.hint')}</p>
  {#if override}<p class="hint">{only ? t('ssoOnly.overrideOn') : t('ssoOnly.override')}</p>{/if}
  <div aria-live="polite"><Alert message={err.message} /></div>
  <div class="row">
    {#if err.code === 'sso_not_proven'}<Button {busy} onclick={prove}>{t('ssoOnly.prove')}</Button>{/if}
    {#if only}
      <Button variant="quiet" {busy} onclick={() => set(false)}>{t('ssoOnly.turnOff')}</Button>
    {:else if !override}
      <Button variant="quiet" {busy} onclick={ask}>{t('ssoOnly.turnOn')}</Button>
    {/if}
  </div>
</div>

<Dialog open={!!who} title={t('ssoOnly.confirmTitle')} onclose={() => (who = null)}>
  <div class="stack">
    <p>{t('ssoOnly.confirmBody')}</p>
    {#if who?.count}
      <div class="stack-sm">
        <p><strong>{t('ssoOnly.unlinked', { count: who.count })}</strong> {creates ? t('ssoOnly.unlinkedCreates') : t('ssoOnly.unlinkedOut')}</p>
        <ul class="who">
          {#each who.users as u (u.username)}
            <li>{u.displayName} <span class="muted">{u.username}</span>{#if u.isAdmin}&nbsp;<span class="badge">{t('ssoOnly.admin')}</span>{/if}</li>
          {/each}
          {#if who.count > who.users.length}<li>{t('ssoOnly.more', { count: who.count - who.users.length })}</li>{/if}
        </ul>
      </div>
    {:else}
      <p>{t('ssoOnly.allLinked')}</p>
    {/if}
    {#if !creates}<p>{t('ssoOnly.newPeople')}</p>{/if}
    <div class="stack-sm">
      <p>{t('ssoOnly.recovery')}</p>
      <pre class="code">gunkly admin allow-password-login</pre>
    </div>
    <div class="row">
      <Button variant="danger" {busy} onclick={() => set(true)}>{t('ssoOnly.confirm')}</Button>
      <Button variant="quiet" onclick={() => (who = null)}>{t('common.cancel')}</Button>
    </div>
  </div>
</Dialog>

<style>
  .who {
    max-block-size: 12rem;
    overflow-y: auto;
    margin: 0;
    padding-inline-start: 1.25em;
  }
</style>
