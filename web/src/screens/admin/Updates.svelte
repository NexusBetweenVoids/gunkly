<script lang="ts">
  import Alert from '../../components/Alert.svelte';
  import Markdown from '../../components/Markdown.svelte';
  import { api } from '../../lib/api';
  import { failure } from '../../lib/errors';
  import { formatDate, t } from '../../lib/i18n';
  import { withStepUp } from '../../lib/stepup.svelte';

  type U = { running: string; latest: string; newer: boolean; ahead: boolean; checking: boolean; changelog: string; checkedAt: string | null; enabled: boolean; canUpdate?: boolean };
  let u = $state<U | null>(null);
  let err = $state('');

  const RETRY_MS = 3000;
  const MAX_TRIES = 5;
  let tries = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  function apply(next: U): void {
    u = next;
    clearTimeout(timer);
    if (next.checking && tries < MAX_TRIES) {
      tries++;
      timer = setTimeout(() => void load(), RETRY_MS);
    }
  }

  async function load(): Promise<void> {
    try {
      apply(await api<U>('GET', '/admin/updates'));
    } catch (x) {
      err = failure(x).message;
    }
  }
  void load();
  $effect(() => () => clearTimeout(timer));

  async function checkNow(): Promise<void> {
    err = '';
    tries = 0;
    try {
      apply(await api<U>('POST', '/admin/updates/check'));
    } catch (x) {
      err = failure(x).message;
    }
  }

  // "Update now": ask the admin's updater, then wait for this server to come back with a new version.
  let updating = $state('');
  let updateErr = $state('');
  async function updateNow(): Promise<void> {
    if (!u) return;
    updateErr = '';
    const from = u.running;
    try {
      const r = await withStepUp(() => api<{ result: string; error?: string; status?: number }>('POST', '/admin/updates/apply'));
      if (r.result === 'failed') {
        updateErr = r.error === 'rejected' ? t('updates.hookRejected', { status: r.status ?? 0 }) : t('updates.hookUnreachable');
        return;
      }
    } catch (x) {
      updateErr = failure(x).message;
      return;
    }
    updating = t('updates.updating');
    const until = Date.now() + 5 * 60_000;
    while (Date.now() < until) {
      await new Promise((ok) => setTimeout(ok, 5000));
      try {
        const now = await api<U>('GET', '/admin/updates');
        if (now.running !== from) {
          updating = t('updates.updated', { v: now.running });
          setTimeout(() => location.reload(), 1500);
          return;
        }
      } catch {
        // restarting: keep waiting
      }
    }
    updating = '';
    updateErr = t('updates.updateTimeout');
  }

  async function toggle(on: boolean): Promise<void> {
    err = '';
    try {
      await withStepUp(() => api('PATCH', '/admin/settings', { updateCheck: on }));
    } catch (x) {
      err = failure(x).message;
    }
    tries = 0;
    await load();
  }
</script>

<section class="card stack" aria-labelledby="ad-updates">
  <h2 id="ad-updates" class="phone-repeat">{t('updates.title')}</h2>
  <div class="live" aria-live="polite"><Alert message={err} /></div>
  {#if u}
    <div class="stack-sm">
      <label class="check"><input type="checkbox" checked={u.enabled} onchange={(e) => toggle(e.currentTarget.checked)} aria-describedby="upd-privacy" />{t('updates.enable')}</label>
      <p class="hint" id="upd-privacy">{t('updates.privacy')}</p>
    </div>
    <p>{t('updates.running', { v: u.running })}</p>
    {#if !u.enabled}
      <p class="muted">{t('updates.off')}</p>
    {:else}
      <p role="status" aria-live="polite" class={{ 'visually-hidden': !u.checking }}>{u.checking ? t('updates.checking') : ''}</p>
    {/if}
    {#if u.enabled && !u.latest}
      {#if !u.checking}<p class="muted">{t('updates.never')}</p>{/if}
    {:else if u.enabled}
      {#if u.ahead}
        <p>{t('updates.unconfirmed', { running: u.running })}</p>
      {:else}
        <p>{t(u.newer ? 'updates.newer' : 'updates.current', { v: u.latest })}</p>
      {/if}
      {#if u.checkedAt}<p class="muted">{t('updates.checked', { date: formatDate(new Date(u.checkedAt)) })}</p>{/if}
      {#if u.newer && u.canUpdate}
        <p><button type="button" class="btn" disabled={!!updating} onclick={updateNow}>{t('updates.updateNow', { v: u.latest })}</button></p>
      {/if}
      {#if updating}<p role="status">{updating}</p>{/if}
      <Alert message={updateErr} />
      {#if u.changelog}
        <h3>{t('updates.changelog')}</h3>
        <div class="changelog" data-testid="changelog"><Markdown source={u.changelog} /></div>
      {/if}
    {/if}
    <div class="actions">
      <button type="button" class="btn" disabled={!u.enabled || u.checking} aria-describedby={u.enabled ? undefined : 'upd-off'} onclick={checkNow}>{t('updates.checkNow')}</button>
    </div>
    {#if !u.enabled}<p class="hint" id="upd-off">{t('updates.checkOffHint')}</p>{/if}
  {/if}
</section>

<style>
  .live:empty {
    display: none;
  }
  .changelog {
    max-block-size: 24rem;
    overflow: auto;
  }
</style>
