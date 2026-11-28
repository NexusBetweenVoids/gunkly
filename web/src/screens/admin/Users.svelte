<script lang="ts">
  import { tick } from 'svelte';
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Confirm from '../../components/Confirm.svelte';
  import Dialog from '../../components/Dialog.svelte';
  import Field from '../../components/Field.svelte';
  import { api } from '../../lib/api';
  import { copyText } from '../../lib/clip';
  import { failure } from '../../lib/errors';
  import { href } from '../../lib/base';
  import { formatDate, t } from '../../lib/i18n';
  import { app } from '../../lib/session.svelte';
  import { withStepUp } from '../../lib/stepup.svelte';
  import { toast } from '../../lib/toast.svelte';

  type U = { id: string; username: string; email?: string; displayName: string; isAdmin: boolean; totpEnabled: boolean; lastActiveAt: string };
  let users = $state<U[]>([]);
  let err = $state('');
  let username = $state('');
  let email = $state('');
  let displayName = $state('');
  let password = $state('');
  let isAdmin = $state(false);
  let creating = $state(false);
  let busy = $state(false);
  let cerr = $state({ code: '', message: '' });
  let resetFor = $state<U | null>(null);
  let newPassword = $state('');
  const pwCodes = ['password_too_short', 'password_too_long', 'password_invalid'];

  type Preview = { deleteHouseholds: { id: string; name: string }[]; transfers: { id: string; name: string; newOwner: string }[]; canDelete: boolean };
  let deleteFor = $state<U | null>(null);
  let preview = $state<Preview | null>(null);
  let confirmName = $state('');
  let derr = $state('');

  async function openDelete(u: U): Promise<void> {
    deleteFor = u;
    preview = null;
    confirmName = '';
    derr = '';
    try {
      preview = await api<Preview>('GET', `/admin/users/${u.id}/deletion-preview`);
    } catch (x) {
      derr = failure(x).message;
    }
  }

  async function remove(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!deleteFor) return;
    busy = true;
    derr = '';
    try {
      await withStepUp(() => api('DELETE', `/admin/users/${deleteFor!.id}`, { confirmUsername: confirmName }));
      deleteFor = null;
      toast(t('admin.deleted'));
      await load();
    } catch (x) {
      const f = failure(x);
      derr = f.code === 'confirmation_mismatch' ? t('admin.deleteMismatch') : f.message;
    } finally {
      busy = false;
    }
  }

  async function openCreate(): Promise<void> {
    creating = true;
    await tick();
    document.querySelector<HTMLInputElement>('#create-user input')?.focus();
  }

  async function load(): Promise<void> {
    try {
      users = await api<U[]>('GET', '/admin/users');
    } catch (x) {
      err = failure(x).message;
    }
  }
  void load();

  async function create(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    cerr = { code: '', message: '' };
    try {
      await withStepUp(() => api('POST', '/admin/users', { username, email, displayName, password, isAdmin }));
      username = email = displayName = password = '';
      isAdmin = false;
      creating = false;
      toast(t('admin.created'));
      await load();
    } catch (x) {
      cerr = failure(x);
    } finally {
      busy = false;
    }
  }

  async function reset(): Promise<void> {
    if (!resetFor) return;
    busy = true;
    try {
      const r = await withStepUp(() => api<{ password: string }>('POST', `/admin/users/${resetFor!.id}/reset-password`));
      newPassword = r.password;
    } catch (x) {
      err = failure(x).message;
      resetFor = null;
    } finally {
      busy = false;
    }
  }
</script>

<section class="card" aria-labelledby="ad-users">
  <h2 id="ad-users" class="phone-repeat">{t('admin.users')}</h2>
  <Alert message={err} />
  <ul class="list">
    {#each users as u (u.id)}
      <li>
        <span>
          <strong>{u.displayName}</strong>
          {#if u.isAdmin}<span class="badge">{t('admin.roleAdmin')}</span>{/if}
          <br /><span class="muted meta">{u.username}{u.email ? ` · ${u.email}` : ''} · {t('admin.lastActive', { date: formatDate(new Date(u.lastActiveAt), { dateStyle: 'medium' }) })}</span>
        </span>
        {#if !u.isAdmin && u.id !== app.user?.id}
          <span class="row user-actions">
            <Button variant="quiet" onclick={() => (resetFor = u)}>{t('admin.reset')}</Button>
            <Button variant="danger" onclick={() => openDelete(u)}>{t('admin.delete')}</Button>
          </span>
        {/if}
      </li>
    {/each}
  </ul>

  {#if creating}
    <h3 class="mt-lg">{t('admin.createUser')}</h3>
    <form class="stack" id="create-user" onsubmit={create}>
      <Field label={t('field.displayName')} bind:value={displayName} required maxlength={100} />
      <Field label={t('field.username')} hint={t('field.usernameHint')} bind:value={username} autocapitalize="none" spellcheck="false" required />
      <Field label={t('field.emailOptional')} type="email" bind:value={email} />
      <Field label={t('admin.tempPassword')} type="password" bind:value={password} autocomplete="new-password" required error={pwCodes.includes(cerr.code) ? cerr.message : ''} />
      <label class="check"><input type="checkbox" bind:checked={isAdmin} />{t('admin.makeAdmin')}</label>
      {#if !pwCodes.includes(cerr.code)}<Alert message={cerr.message} />{/if}
      <div class="actions">
        <Button type="submit" {busy}>{t('admin.create')}</Button>
        <Button variant="quiet" onclick={() => ((creating = false), (cerr = { code: '', message: '' }))}>{t('common.cancel')}</Button>
      </div>
    </form>
  {:else}
    <div class="actions mt-md"><Button variant="quiet" onclick={openCreate}>{t('admin.create')}</Button></div>
  {/if}
</section>

<Confirm
  open={!!resetFor && !newPassword}
  title={t('admin.resetTitle', { name: resetFor?.displayName ?? '' })}
  message={t('admin.resetWarn')}
  confirmLabel={t('admin.reset')}
  {busy}
  onconfirm={reset}
  oncancel={() => (resetFor = null)}
/>
<Dialog open={!!deleteFor} title={t('admin.deleteTitle', { name: deleteFor?.displayName ?? '' })} onclose={() => (deleteFor = null)}>
  <form class="stack" onsubmit={remove}>
    <p>{t('admin.deleteIntro')}</p>
    {#if preview}
      {#if preview.deleteHouseholds.length}
        <p>{t('admin.deleteHouseholds')}</p>
        <ul>{#each preview.deleteHouseholds as h (h.id)}<li>{h.name}</li>{/each}</ul>
      {/if}
      {#if preview.transfers.length}
        <p>{t('admin.deleteTransfers')}</p>
        <ul>{#each preview.transfers as h (h.id)}<li>{t('admin.deleteTransfer', { household: h.name, name: h.newOwner })}</li>{/each}</ul>
      {/if}
      {#if preview.canDelete}
        <Field label={t('admin.deleteConfirmLabel', { username: deleteFor?.username ?? '' })} bind:value={confirmName} autocomplete="off" autocapitalize="none" spellcheck="false" required />
      {:else}
        <p>{t('admin.deleteNeeds2fa')} <a href={href('/settings/security')}>{t('admin.deleteAdd2fa')} <span aria-hidden="true">&rsaquo;</span></a></p>
      {/if}
    {/if}
    <div aria-live="polite"><Alert message={derr} /></div>
    <div class="actions">
      {#if preview?.canDelete}<Button type="submit" variant="danger" {busy}>{t('admin.deleteConfirm')}</Button>{/if}
      <Button variant="quiet" onclick={() => (deleteFor = null)}>{t('common.cancel')}</Button>
    </div>
  </form>
</Dialog>
<Dialog
  open={!!newPassword}
  title={t('password.new')}
  onclose={() => {
    newPassword = '';
    resetFor = null;
  }}
>
  <div class="stack">
    <p>{t('admin.newPasswordBody')}</p>
    <p class="mono">{newPassword}</p>
    <div class="row">
      <Button variant="quiet" onclick={() => copyText(newPassword)}>{t('common.copy')}</Button>
      <Button
        onclick={() => {
          newPassword = '';
          resetFor = null;
        }}>{t('common.done')}</Button
      >
    </div>
  </div>
</Dialog>

<style>
  /* Same size as the other settings lists (name, then a smaller muted line). */
  .meta {
    font-size: 0.875rem;
  }
  .user-actions {
    gap: 4px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
</style>
