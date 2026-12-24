<script lang="ts">
  import { tick } from 'svelte';
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Confirm from '../../components/Confirm.svelte';
  import Dialog from '../../components/Dialog.svelte';
  import Field from '../../components/Field.svelte';
  import { api } from '../../lib/api';
  import { copyText } from '../../lib/clip';
  import { failure, fieldOf, focusInvalid, type Failure } from '../../lib/errors';
  import { href } from '../../lib/base';
  import { formatDate, t } from '../../lib/i18n';
  import { app } from '../../lib/session.svelte';
  import { withStepUp } from '../../lib/stepup.svelte';
  import { toast } from '../../lib/toast.svelte';

  type U = { id: string; username: string; email?: string; displayName: string; isAdmin: boolean; totpEnabled: boolean; lastActiveAt: string };
  let users = $state<U[]>([]);
  const PAGE = 10;
  let query = $state('');
  let page = $state(1);
  // The server lists users by username; the admin can sort by last activity instead
  // (oldest first finds accounts nobody uses any more).
  type Sort = 'name' | 'recent' | 'idle';
  let sort = $state<Sort>('name');
  const activeAt = (u: U): number => new Date(u.lastActiveAt).getTime();
  const sorted = $derived(
    sort === 'name' ? users : [...users].sort((a, b) => (sort === 'recent' ? activeAt(b) - activeAt(a) : activeAt(a) - activeAt(b))),
  );
  // Case- and accent-insensitive, so "garcia" finds García.
  const fold = (v: string): string => v.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
  const matches = $derived.by(() => {
    const q = fold(query.trim());
    if (!q) return sorted;
    return sorted.filter((u) => [u.displayName, u.username, u.email ?? ''].some((v) => fold(v).includes(q)));
  });
  const pages = $derived(Math.max(1, Math.ceil(matches.length / PAGE)));
  const current = $derived(Math.min(page, pages)); // stays in range after a delete or a narrower search
  const shown = $derived(matches.slice((current - 1) * PAGE, current * PAGE));
  let err = $state('');
  let username = $state('');
  let email = $state('');
  let displayName = $state('');
  let password = $state('');
  let isAdmin = $state(false);
  let creating = $state(false);
  let busy = $state(false);
  let cerr = $state<Failure>({ code: '', message: '' });
  const on = (field: string) => (fieldOf(cerr) === field ? cerr.message : '');
  let resetFor = $state<U | null>(null);
  let newPassword = $state('');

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
      focusInvalid(document.getElementById('create-user')!);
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
  <div class="row filters">
    <div class="field search">
      <label for="user-search">{t('admin.searchUsers')}</label>
      <input id="user-search" type="search" bind:value={query} oninput={() => (page = 1)} autocomplete="off" autocapitalize="none" spellcheck="false" aria-describedby="user-count" />
    </div>
    <div class="field sort">
      <label for="user-sort">{t('admin.sortUsers')}</label>
      <select id="user-sort" bind:value={sort} onchange={() => (page = 1)}>
        <option value="name">{t('admin.sortName')}</option>
        <option value="recent">{t('admin.sortRecent')}</option>
        <option value="idle">{t('admin.sortIdle')}</option>
      </select>
    </div>
  </div>
  <p class="muted meta" id="user-count" aria-live="polite">
    {#if matches.length}{t('admin.usersShown', { from: (current - 1) * PAGE + 1, to: (current - 1) * PAGE + shown.length, total: matches.length })}{:else if query.trim()}{t('admin.noMatch')}{/if}
  </p>
  {#if shown.length}
    <div class="table-box">
    <table class="users" aria-labelledby="ad-users">
      <thead>
        <tr>
          <th scope="col">{t('admin.colName')}</th>
          <th scope="col">{t('admin.colLastActive')}</th>
          <th scope="col"><span class="visually-hidden">{t('admin.colActions')}</span></th>
        </tr>
      </thead>
      <tbody>
        {#each shown as u (u.id)}
          <tr>
            <td>
              <strong>{u.displayName}</strong>
              {#if u.isAdmin}<span class="badge">{t('admin.roleAdmin')}</span>{/if}
              <br /><span class="muted meta who">{u.username}{u.email ? ` · ${u.email}` : ''}</span>
            </td>
            <td class="meta nowrap"><span class="phone-label muted">{t('admin.colLastActive')}:</span>{formatDate(new Date(u.lastActiveAt), { dateStyle: 'medium' })}</td>
            <td class="actions-cell">
              {#if !u.isAdmin && u.id !== app.user?.id}
                <span class="row user-actions">
                  <Button variant="quiet" onclick={() => (resetFor = u)}>{t('admin.reset')}</Button>
                  <Button variant="danger" onclick={() => openDelete(u)}>{t('admin.delete')}</Button>
                </span>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    </div>
  {/if}
  {#if pages > 1}
    <nav class="pager" aria-label={t('admin.pages')}>
      <Button variant="quiet" disabled={current <= 1} onclick={() => (page = current - 1)}>{t('admin.pagePrev')}</Button>
      <span class="muted meta">{t('admin.pageOf', { page: current, pages })}</span>
      <Button variant="quiet" disabled={current >= pages} onclick={() => (page = current + 1)}>{t('admin.pageNext')}</Button>
    </nav>
  {/if}

  {#if creating}
    <h3 class="mt-lg">{t('admin.createUser')}</h3>
    <form class="stack" id="create-user" onsubmit={create}>
      <Field label={t('field.displayName')} bind:value={displayName} required maxlength={100} error={on('displayName')} />
      <Field label={t('field.username')} hint={t('field.usernameHint')} bind:value={username} autocapitalize="none" spellcheck="false" required error={on('username')} />
      <Field label={t('field.emailOptional')} type="email" bind:value={email} error={on('email')} />
      <Field label={t('admin.tempPassword')} type="password" bind:value={password} autocomplete="new-password" required error={on('password')} />
      <label class="check"><input type="checkbox" bind:checked={isAdmin} />{t('admin.makeAdmin')}</label>
      {#if !fieldOf(cerr)}<Alert message={cerr.message} />{/if}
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
    flex-wrap: nowrap;
    justify-content: flex-end;
  }
  .filters {
    gap: 12px;
    align-items: start;
  }
  /* Side by side when there is room, one under the other on a phone. */
  .search {
    flex: 1 1 14rem;
    max-inline-size: 28rem;
  }
  .sort {
    flex: 1 1 14rem;
    max-inline-size: 20rem;
  }
  .users {
    inline-size: 100%;
    border-collapse: collapse;
  }
  .users th {
    text-align: start;
    white-space: nowrap;
    hyphens: manual;
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--text-2);
    padding-block: 8px;
    padding-inline: 0 16px;
    border-block-end: 1px solid var(--border);
  }
  .users td {
    padding-block: 12px;
    padding-inline: 0 16px;
    vertical-align: middle;
    border-block-end: 1px solid var(--border);
  }
  .who {
    overflow-wrap: anywhere; /* long email addresses break rather than push the buttons out */
  }
  .table-box {
    container-type: inline-size;
  }
  .users tr > :last-child {
    padding-inline-end: 0;
  }
  .nowrap {
    white-space: nowrap;
  }
  .actions-cell {
    text-align: end;
    inline-size: 1%; /* as narrow as its buttons, so every row's buttons line up on the right */
  }
  .phone-label {
    display: none;
    margin-inline-end: 0.25em;
  }
  .user-actions :global(button) {
    white-space: nowrap;
    hyphens: manual;
  }
  .pager {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-block-start: 12px;
  }
  /* Narrow cards (phones, small windows): each user becomes a stacked block; the column headings
     are read by screen readers only. */
  @container (max-width: 34rem) {
    .users thead {
      position: absolute;
      inline-size: 1px;
      block-size: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
    .users tr {
      display: block;
      padding-block: 12px;
      border-block-end: 1px solid var(--border);
    }
    .users td {
      display: block;
      padding: 0;
      border: 0;
      inline-size: auto;
      text-align: start;
    }
    .phone-label {
      display: inline;
    }
    .actions-cell .user-actions {
      justify-content: flex-start;
      flex-wrap: wrap;
      margin-block-start: 8px;
    }
  }
</style>
