<script lang="ts">
  import { appOrigin } from '../../lib/base';
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Field from '../../components/Field.svelte';
  import { api } from '../../lib/api';
  import { copyText } from '../../lib/clip';
  import { failure } from '../../lib/errors';
  import { formatDate, t, type Key } from '../../lib/i18n';
  import { toast } from '../../lib/toast.svelte';
  import type { Invite, Role } from '../../lib/types';

  const roleLabel: Record<Role, Key> = { owner: 'role.owner', member: 'role.member', guest: 'role.guest' };
  let { id }: { id: string } = $props();
  const expiries: { hours: number; label: Key }[] = [
    { hours: 24, label: 'invite.exp1' },
    { hours: 72, label: 'invite.exp3' },
    { hours: 168, label: 'invite.exp7' },
  ];

  // "30 Nov, 14:55" in the viewer's language; the year only when it is not this year.
  const when = (iso: string): string => {
    const d = new Date(iso);
    const year = d.getFullYear() === new Date().getFullYear() ? {} : { year: 'numeric' as const };
    return formatDate(d, { day: 'numeric', month: 'short', ...year, hour: 'numeric', minute: '2-digit' });
  };
  let invites = $state<Invite[]>([]);
  let role = $state<Role>('member');
  let hours = $state(72);
  let several = $state(false);
  let maxUses = $state(5);
  let link = $state('');
  let busy = $state(false);
  let err = $state('');

  async function load(): Promise<void> {
    try {
      invites = await api<Invite[]>('GET', `/households/${id}/invites`);
    } catch (x) {
      err = failure(x).message;
    }
  }
  $effect(() => {
    void id;
    void load();
  });

  async function create(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    err = '';
    try {
      const inv = await api<Invite>('POST', `/households/${id}/invites`, { role, expiresInHours: hours, maxUses: several ? Math.min(100, Math.max(1, Math.floor(maxUses) || 1)) : 1 });
      link = `${appOrigin()}/invite/${inv.token}`;
      await load();
    } catch (x) {
      err = failure(x).message;
    } finally {
      busy = false;
    }
  }

  async function revoke(inv: Invite): Promise<void> {
    err = '';
    try {
      await api('DELETE', `/households/${id}/invites/${inv.id}`);
      toast(t('invite.revoked'));
    } catch (x) {
      err = failure(x).message;
    }
    await load();
  }
  // What the chosen role may do, so owners don't pick blind.
  const roleHint = { member: 'invite.roleMemberHint', guest: 'invite.roleGuestHint', owner: 'invite.roleOwnerHint' } as const;
</script>

<section class="card" aria-labelledby="h-invites">
  <h2 id="h-invites">{t('invite.heading')}</h2>
  <form class="stack" onsubmit={create}>
    <div class="row">
      <Field label={t('invite.role')}>
        {#snippet children({ id: fid })}
          <select id={fid} bind:value={role}>
            {#each ['member', 'guest', 'owner'] as const as r (r)}<option value={r}>{t(roleLabel[r])}</option>{/each}
          </select>
        {/snippet}
      </Field>
      <Field label={t('invite.expires')}>
        {#snippet children({ id: fid })}
          <select id={fid} bind:value={hours}>
            {#each expiries as x (x.hours)}<option value={x.hours}>{t(x.label)}</option>{/each}
          </select>
        {/snippet}
      </Field>
      <Field label={t('invite.usesLabel')}>
        {#snippet children({ id: fid })}
          <select id={fid} bind:value={several}>
            <option value={false}>{t('invite.usesOne')}</option>
            <option value={true}>{t('invite.usesMany')}</option>
          </select>
        {/snippet}
      </Field>
      {#if several}
        <Field label={t('invite.usesCount')}>
          {#snippet children({ id: fid })}
            <input id={fid} type="number" min="2" max="100" inputmode="numeric" bind:value={maxUses} />
          {/snippet}
        </Field>
      {/if}
    </div>
    <p class="hint" aria-live="polite">{t(roleHint[role])}</p>
    <div><Button type="submit" {busy}>{t('invite.create')}</Button></div>
  </form>
  <Alert message={err} />
  {#if link}
    <div class="stack-sm mt-md">
      <p class="label" id="new-invite">{t('invite.newLink')}</p>
      <p class="mono" aria-labelledby="new-invite">{link}</p>
      <p class="hint">{t('invite.linkOnce')}</p>
      <div><Button variant="quiet" onclick={() => copyText(link)}>{t('common.copy')}</Button></div>
    </div>
  {/if}
  <h3 class="mt-lg">{t('invite.active')}</h3>
  {#if invites.length === 0}
    <p class="muted">{t('invite.none')}</p>
  {:else}
    <ul class="list">
      {#each invites as inv (inv.id)}
        <li>
          <span class="inv">{[t(roleLabel[inv.role]), t('invite.usesLeft', { count: inv.maxUses - inv.uses }), t('invite.expiresOn', { date: when(inv.expiresAt) })].join(' · ')}</span>
          <button type="button" class="revoke" onclick={() => revoke(inv)}>{t('invite.revoke')}</button>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .list > li:has(.inv) {
    flex-wrap: nowrap;
  }
  .inv {
    flex: 1;
    min-inline-size: 0;
  }
  .revoke {
    flex: none;
    min-block-size: var(--tap);
    padding-block: 0;
    padding-inline: 8px 0;
    border: 0;
    background: transparent;
    color: var(--danger);
    font-weight: 600;
    cursor: pointer;
  }
  .revoke:hover {
    text-decoration: underline;
  }
</style>
