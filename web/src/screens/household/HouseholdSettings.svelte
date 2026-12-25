<script lang="ts" module>
  import { href } from '../../lib/base';
  import type { Group } from '../../components/SettingsLayout.svelte';
  import { t as tr, type Key as K } from '../../lib/i18n';
  import type { Household as H } from '../../lib/types';

  /** The household groups this member can see; guests get people, connections and data only. */
  export function householdGroups(hh: H): Group[] {
    const g = (id: string, label: K, hint: K, icon: Group['icon']): Group => ({ id, label: tr(label), hint: tr(hint), icon });
    const member = hh.role !== 'guest';
    return [
      ...(hh.role === 'owner' || (member && hh.areasEnabled) ? [g('general', 'household.group.general', 'household.group.generalHint', 'sliders')] : []),
      g('people', 'household.group.people', 'household.group.peopleHint', 'users'),
      ...(member ? [g('notifications', 'household.group.notifications', 'household.group.notificationsHint', 'bell')] : []),
      g('connections', 'household.group.connections', 'household.group.connectionsHint', 'link'),
      g('data', 'household.group.data', 'household.group.dataHint', 'download'),
    ];
  }
</script>

<script lang="ts">
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Confirm from '../../components/Confirm.svelte';
  import Channels from '../../components/Channels.svelte';
  import Deliveries from '../../components/Deliveries.svelte';
  import Field from '../../components/Field.svelte';
  import Select from '../../components/Select.svelte';
  import TimeZone from '../../components/TimeZone.svelte';
  import Dialog from '../../components/Dialog.svelte';
  import { api, ApiError } from '../../lib/api';
  import { failure } from '../../lib/errors';
  import { formatDate, t, type Key } from '../../lib/i18n';
  import { navigate } from '../../lib/router.svelte';
  import { app, refreshHouseholds } from '../../lib/session.svelte';
  import { toast } from '../../lib/toast.svelte';
  import type { Household, Member, Role } from '../../lib/types';
  import { zones } from '../../lib/zones';
  import Lazy from '../../components/Lazy.svelte';
  import Areas from './Areas.svelte';
  import Feeds from './Feeds.svelte';
  import Invites from './Invites.svelte';

  const roleLabel: Record<Role, Key> = { owner: 'role.owner', member: 'role.member', guest: 'role.guest' };
  // One group of the current household's settings, inside the Settings screen.
  let { id, group }: { id: string; group: string } = $props();

  let hh = $state<Household | null>(null);
  let members = $state<Member[]>([]);
  let loadErr = $state('');

  let name = $state('');
  let timezone = $state('');
  let preset = $state('');
  let areasEnabled = $state(false);
  let quiet = $state(false);
  let qStart = $state('22:00');
  let qEnd = $state('07:00');
  let busy = $state(false);
  let err = $state({ code: '', message: '' });
  let tzErr = $state('');
  let confirmLeave = $state(false);
  let removing = $state<Member | null>(null);
  // Leaving can need a successor (owner_required) or a delete confirmation (household_would_be_deleted).
  let candidates = $state<{ userId: string; displayName: string }[] | null>(null);
  let newOwner = $state('');
  let confirmDelete = $state(false);
  let leaveErr = $state('');

  const isOwner = $derived(hh?.role === 'owner');
  const hm = (m: number) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
  const mins = (v: string) => Number(v.slice(0, 2)) * 60 + Number(v.slice(3, 5));

  async function load(): Promise<void> {
    loadErr = '';
    try {
      [hh, members] = await Promise.all([
        api<Household>('GET', `/households/${id}`),
        api<Member[]>('GET', `/households/${id}/members`),
      ]);
      name = hh.name;
      timezone = hh.timezone;
      preset = hh.defaultReminderPreset ?? '';
      areasEnabled = hh.areasEnabled;
      quiet = !!hh.quietHours;
      if (hh.quietHours) [qStart, qEnd] = [hm(hh.quietHours.start), hm(hh.quietHours.end)];
    } catch (x) {
      hh = null;
      loadErr = failure(x).message;
    }
  }
  $effect(() => {
    void id;
    void load();
  });

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    err = { code: '', message: '' };
    tzErr = zones.includes(timezone) || timezone === hh?.timezone ? '' : t('field.timezoneInvalid');
    if (tzErr) return;
    busy = true;
    try {
      await api('PATCH', `/households/${id}`, {
        name: name.trim(),
        timezone,
        defaultReminderPreset: preset,
        areasEnabled,
        quietHours: quiet ? { start: mins(qStart), end: mins(qEnd) } : null,
      });
      await refreshHouseholds();
      await load();
      toast(t('common.saved'));
    } catch (x) {
      err = failure(x);
    } finally {
      busy = false;
    }
  }

  let memberErr = $state('');
  async function setRole(m: Member, role: string): Promise<void> {
    memberErr = '';
    try {
      await api('PATCH', `/households/${id}/members/${m.userId}`, { role });
      toast(t('common.saved'));
    } catch (x) {
      memberErr = failure(x).message;
    }
    await load();
  }

  async function remove(m: Member): Promise<void> {
    busy = true;
    memberErr = '';
    try {
      await api('DELETE', `/households/${id}/members/${m.userId}`);
      removing = null;
      await load();
    } catch (x) {
      memberErr = failure(x).message;
      removing = null;
    } finally {
      busy = false;
    }
  }
  async function leave(extra: { newOwner?: string; confirmDelete?: boolean } = {}): Promise<void> {
    busy = true;
    leaveErr = '';
    try {
      await api('DELETE', `/households/${id}/members/${me?.userId}`, extra);
      confirmLeave = false;
      candidates = null;
      confirmDelete = false;
      await refreshHouseholds();
      navigate('/');
    } catch (x) {
      confirmLeave = false;
      if (x instanceof ApiError && x.code === 'owner_required') {
        const hs = (x.body as { households?: { id: string; candidates: { userId: string; displayName: string }[] }[] } | null)?.households ?? [];
        candidates = (hs.find((h) => h.id === id) ?? hs[0])?.candidates ?? [];
        newOwner = candidates[0]?.userId ?? '';
      } else if (x instanceof ApiError && x.code === 'household_would_be_deleted') {
        candidates = null;
        confirmDelete = true;
      } else {
        leaveErr = failure(x).message;
        candidates = null;
        confirmDelete = false;
      }
    } finally {
      busy = false;
    }
  }
  const me = $derived(members.find((m) => m.userId === app.user?.id));
  // Nobody else who can use the household (guests can't): leaving deletes it, so say so up front.
  const lastOne = $derived(!members.some((m) => m.userId !== app.user?.id && m.role !== 'guest'));
</script>

{#if loadErr}
  <Alert message={loadErr} />
{:else if hh}
  {#if group === 'general'}
    {#if isOwner}
      <section class="card" aria-labelledby="h-settings">
        <h2 id="h-settings" class="phone-repeat">{t('household.group.general')}</h2>
        <form class="stack" onsubmit={save}>
          <Field label={t('household.name')} bind:value={name} required maxlength={100} />
          <TimeZone bind:value={timezone} error={tzErr} />
          <Select
            label={t('household.defaultReminder')}
            hint={t('household.defaultReminderHint')}
            bind:value={preset}
            options={[
              { value: '', label: t('reminder.none') },
              { value: 'gentle', label: t('reminder.gentle') },
              { value: 'nag', label: t('reminder.nag') },
            ]}
          />
          <div class="stack-sm">
            <label class="check"><input type="checkbox" bind:checked={areasEnabled} />{t('household.areasEnabled')}</label>
            <p class="hint">{t('household.areasEnabledHint')}</p>
          </div>
          <div class="stack-sm">
            <label class="check"><input type="checkbox" bind:checked={quiet} aria-describedby="quiet-hint" />{t('household.quiet')}</label>
            <p class="hint" id="quiet-hint">{t('household.quietHint')}</p>
            {#if quiet}
              <div class="row">
                <Field label={t('household.quietStart')} type="time" bind:value={qStart} required />
                <Field label={t('household.quietEnd')} type="time" bind:value={qEnd} required />
              </div>
            {/if}
          </div>
          <Alert message={err.message} />
          <div><Button type="submit" {busy}>{t('common.save')}</Button></div>
        </form>
      </section>
    {/if}
      {#if hh!.role !== 'guest' && hh!.areasEnabled}<Areas {id} owner={isOwner} />{/if}
  {:else if group === 'people'}
    <section class="card" aria-labelledby="h-members">
      <h2 id="h-members">{t('household.members')}</h2>
      <Alert message={memberErr} />
      <ul class="members">
        {#each members as m (m.userId)}
          {const self = $derived(m.userId === app.user?.id)}
          {const manage = $derived(isOwner && !self)}
          <li>
            <span class="who">
              <strong>{self ? t('household.nameYou', { name: m.displayName }) : m.displayName}</strong>
              <span class="muted">{t('household.joined', { date: formatDate(new Date(m.joinedAt), { dateStyle: 'medium' }) })}</span>
            </span>
            {#if manage}
              <label class="visually-hidden" for="role-{m.userId}">{t('household.roleFor', { name: m.displayName })}</label>
              <select id="role-{m.userId}" class="role" value={m.role} onchange={(e) => setRole(m, e.currentTarget.value)}>
                {#each ['owner', 'member', 'guest'] as const as r (r)}
                  <option value={r}>{t(roleLabel[r])}</option>
                {/each}
              </select>
              <button type="button" class="remove" aria-label={t('household.removeFor', { name: m.displayName })} onclick={() => (removing = m)}>{t('household.remove')}</button>
            {:else}
              <span class="role static">{t(roleLabel[m.role])}</span>
              {#if isOwner}<span class="remove" aria-hidden="true"></span>{/if}
            {/if}
          </li>
        {/each}
      </ul>
    </section>
      {#if isOwner}<Invites {id} />{/if}
  {:else if group === 'notifications'}
    <Channels base="/households/{id}/channels" title={t('channels.householdTitle')} intro={t('channels.householdIntro')} id="hh" />
    <Deliveries path="/households/{id}/deliveries" title={t('delivery.householdTitle')} id="hh" />
  {:else if group === 'connections'}
    <Feeds {id} />
    {#if isOwner && app.instance.webhooksEnabled}
      <Lazy load={() => import('./Webhooks.svelte')} ns={['household']} props={{ id }} />
    {/if}
  {:else}
    {#if hh!.role !== 'guest'}<Lazy load={() => import('./Transfer.svelte')} props={{ id }} />{/if}
    <section class="card" aria-labelledby="h-more">
      <h2 id="h-more">{t('household.more')}</h2>
      <p class="muted">{t('household.moreHint')}</p>
      <p><a class="btn btn-quiet" href={href('/households/new')}>{t('household.createAnother')}</a></p>
    </section>

    <section class="card" aria-labelledby="h-leave">
      <h2 id="h-leave">{t('household.leave')}</h2>
      <p class="muted">{lastOne ? t('household.leaveDeleteWarn') : t('household.leaveWarn')}</p>
      <div aria-live="polite"><Alert message={leaveErr} /></div>
      <Button variant="danger" onclick={() => (lastOne ? (confirmDelete = true) : (confirmLeave = true))}>{t('household.leave')}</Button>
    </section>
  {/if}

  <Confirm
    open={confirmLeave}
    title={t('household.leaveTitle', { name: hh.name })}
    message={t('household.leaveWarn')}
    confirmLabel={t('household.leave')}
    {busy}
    onconfirm={() => leave()}
    oncancel={() => (confirmLeave = false)}
  />
  <Dialog open={!!candidates} title={t('household.leaveOwnerTitle', { name: hh.name })} onclose={() => (candidates = null)}>
    <form
      class="stack"
      onsubmit={(e) => {
        e.preventDefault();
        void leave({ newOwner });
      }}
    >
      <p>{t('household.leaveOwnerWarn')}</p>
      <Select label={t('household.leaveNewOwner')} bind:value={newOwner} options={(candidates ?? []).map((c) => ({ value: c.userId, label: c.displayName }))} />
      <div class="row">
        <Button type="submit" variant="danger" {busy}>{t('household.leave')}</Button>
        <Button variant="quiet" onclick={() => (candidates = null)}>{t('common.cancel')}</Button>
      </div>
    </form>
  </Dialog>
  <Confirm
    open={confirmDelete}
    title={t('household.leaveDeleteTitle', { name: hh.name })}
    message={t('household.leaveDeleteWarn')}
    confirmLabel={t('household.leaveDeleteConfirm')}
    {busy}
    onconfirm={() => leave({ confirmDelete: true })}
    oncancel={() => (confirmDelete = false)}
  />
  <Confirm
    open={!!removing}
    title={t('household.removeTitle', { name: removing?.displayName ?? '' })}
    message={t('household.removeWarn')}
    confirmLabel={t('household.remove')}
    {busy}
    onconfirm={() => removing && remove(removing)}
    oncancel={() => (removing = null)}
  />
{:else}
  <p role="status" class="muted">{t('common.loading')}</p>
{/if}

<style>
  .members {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .members li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    padding-block: 10px;
    border-block-start: 1px solid var(--border);
  }
  .members li:first-child {
    border-block-start: 0;
  }
  .who {
    flex: 1 1 12rem;
    display: grid;
    min-inline-size: 0;
  }
  .who .muted {
    font-size: 0.875rem;
    font-weight: 400;
  }
  .role {
    inline-size: 9rem;
    flex: none;
  }
  .role.static {
    display: inline-flex;
    align-items: center;
    min-block-size: var(--tap);
    padding-inline: 13px;
    color: var(--text-2);
  }
  .remove {
    flex: none;
    min-inline-size: 5.5rem;
    min-block-size: var(--tap);
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--danger);
    font-weight: 600;
    text-align: end;
    cursor: pointer;
  }
  /* Phones: name and date on one line, role and Remove below it (Remove at the end). */
  @media (max-width: 47.99rem) {
    /* A row nobody can manage stays compact: its role sits beside the name, without the Remove
       placeholder that only keeps the columns aligned on wider screens. */
    .role.static {
      padding-inline: 0;
      min-block-size: 0;
    }
    span.remove {
      display: none;
    }
    .remove {
      margin-inline-start: auto;
    }
  }
  button.remove:hover {
    text-decoration: underline;
  }
</style>
