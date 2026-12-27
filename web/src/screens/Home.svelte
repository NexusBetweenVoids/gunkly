<script lang="ts">
  import { href } from '../lib/base';
  import type { Component } from 'svelte';
  import Alert from '../components/Alert.svelte';
  import ChoreRow from '../components/ChoreRow.svelte';
  import { api } from '../lib/api';
  import { completeChore } from '../lib/complete';
  import { failure } from '../lib/errors';
  import { formatDate, t, type Key } from '../lib/i18n';
  import { pageTitle } from '../lib/page';
  import { app, currentHousehold } from '../lib/session.svelte';
  import { undone } from '../lib/toast.svelte';
  import type { Area, Chore, Member, Status } from '../lib/types';

  const groups: { id: Status; title: Key; empty: Key }[] = [
    { id: 'overdue', title: 'home.overdue', empty: 'home.empty.overdue' },
    { id: 'today', title: 'home.dueToday', empty: 'home.empty.dueToday' },
    { id: 'thisWeek', title: 'home.thisWeek', empty: 'home.empty.thisWeek' },
    { id: 'later', title: 'home.later', empty: 'home.empty.later' },
  ];

  let chores = $state<Chore[]>([]);
  let areas = $state<Area[]>([]);
  let members = $state<Member[]>([]);
  let mine = $state(false);
  let archived = $state(false);
  let area = $state('');
  let q = $state(new URLSearchParams(location.search).get('q') ?? ''); // lives in the URL only
  function setQ(v: string): void {
    q = v;
    const u = new URL(location.href);
    if (v) u.searchParams.set('q', v);
    else u.searchParams.delete('q');
    history.replaceState(null, '', u);
  }
  let loaded = $state(false);
  let mineUseful = $state(false); // set by load()
  // The offer of reminders on this device is its own small chunk, loaded once a household shows.
  let Prompt = $state.raw<Component | null>(null);
  $effect(() => {
    if (hh && !Prompt) void import('../components/PushPrompt.svelte').then((m) => (Prompt = m.default));
  });
  let err = $state('');
  let doneErr = $state('');

  const hh = $derived(app.hhId);
  const canEdit = $derived(currentHousehold()?.role !== 'guest');
  const base = $derived(`/households/${hh}`);
  const areasOn = $derived(!!currentHousehold()?.areasEnabled);

  let loads = 0;
  async function load(): Promise<void> {
    err = '';
    const [arch, of, v, n] = [archived, hh, changes, ++loads];
    const late = () => n !== loads || of !== hh || arch !== archived; // loaded again (after an undo), or the household or list was switched
    try {
      const q = arch ? '?archived=1' : '';
      const [c, a, m] = await Promise.all([
        api<Chore[]>('GET', `${base}/chores${q}`),
        areasOn ? api<Area[]>('GET', `${base}/areas`) : Promise.resolve([] as Area[]),
        api<Member[]>('GET', `${base}/members`),
      ]);
      if (late()) return;
      if (v !== changes) return void (await load()); // a chore was done meanwhile: this answer is from before
      // Whether Mine is offered is decided on the active list only, so the toggle (and the Archived box beside
      // it) stays put while archived chores are shown, and the choice carries over between the two lists.
      if (!arch) mineUseful = m.length > 1 && c.some((x) => x.assignees.length) && c.some((x) => !mineOk(x)); // alone, every chore is yours anyway
      [chores, areas, members] = [c.filter((x) => !completing.has(x.id)), a, m];
    } catch (x) {
      if (late()) return;
      err = failure(x).message;
    }
    loaded = true;
  }
  $effect(() => {
    void [hh, archived, areasOn, undone.count];
    if (hh) void load();
  });
  $effect(() => {
    void hh;
    mine = remembered(hh);
    mineUseful = false;
    [area, areas] = ['', []];
    [chores, loaded] = [[], false]; // not the last household's, also when loading fails
  });
  // "Mine": chores assigned to me (unassigned ones are not). For a chore that takes turns, only while it is my turn.
  // Offered once the household has someone else in it and some chore is not mine.
  const mineOk = (c: Chore) => (c.rotation ? c.turnUserId === app.user?.id : c.assignees.includes(app.user?.id ?? ''));
  // The choice stays on this device, per household, until switched back.
  const mineKey = (of: string) => `gunkly.mine.${of}`;
  function remembered(of: string): boolean {
    try {
      return !!of && localStorage.getItem(mineKey(of)) === '1';
    } catch {
      return false;
    }
  }
  function setMine(v: boolean): void {
    mine = v;
    try {
      if (v) localStorage.setItem(mineKey(hh), '1');
      else localStorage.removeItem(mineKey(hh));
    } catch {
      // storage unavailable: the choice lasts until the page is left
    }
  }
  const showMine = $derived(mine && mineUseful);
  $effect(() => {
    if (loaded && !mineUseful) mine = false;
  });

  const areaName = (id: string | null) => !areasOn ? '' : areas.find((a) => a.id === id)?.name ?? '';
  const turnName = (c: Chore) => (c.rotation && c.turnUserId ? members.find((m) => m.userId === c.turnUserId)?.displayName ?? '' : '');
  const who = (c: Chore) => c.assignees.map((id) => members.find((m) => m.userId === id)?.displayName ?? '').filter(Boolean);
  const everyone = $derived(members.map((m) => m.displayName));
  const needle = $derived(q.trim().toLocaleLowerCase());
  const matches = (c: Chore) => !needle || [c.name, areaName(c.areaId), ...who(c)].some((s) => s.toLocaleLowerCase().includes(needle));
  const scoped = $derived(showMine ? chores.filter(mineOk) : chores);
  const visible = $derived(scoped.filter((c) => (!areasOn || !area || c.areaId === area) && matches(c)));
  const rest = $derived(visible.filter((c) => !groups.some((g) => g.id === c.status)));

  // Chores being marked done stay off the list until the answer is in, also when it loads again meanwhile.
  const completing = new Set<string>();
  let changes = 0;
  const others = (id: string) => chores.filter((x) => x.id !== id);
  async function done(c: Chore): Promise<void> {
    if (completing.has(c.id)) return;
    completing.add(c.id);
    doneErr = '';
    const of = hh;
    const i = chores.findIndex((x) => x.id === c.id);
    chores = others(c.id); // optimistic
    try {
      const next = await completeChore(base, c, (m) => (doneErr = m));
      if (!archived && of === hh && !next.archivedAt) chores = [...others(c.id), next]; // a one-off chore is archived now
    } catch (x) {
      if (of !== hh) return;
      const rest = others(c.id);
      chores = [...rest.slice(0, i), c, ...rest.slice(i)]; // roll back
      doneErr = failure(x).message;
    } finally {
      completing.delete(c.id);
      changes++;
    }
  }
</script>

<h1 {@attach pageTitle(() => t('home.title'))}>{t('home.title')}</h1>
<p class="muted">{t('home.today', { date: formatDate(new Date(), { dateStyle: 'full', timeZone: app.user?.timeZone || currentHousehold()?.timezone }) })}</p>

{#if !hh}
  <section class="card stack" aria-labelledby="h-welcome">
    <h2 id="h-welcome" class="card-title">{t('home.welcome')}</h2>
    <p class="card-desc">{t('home.noHousehold')}</p>
    <div class="actions"><a class="btn" href={href('/welcome')}>{t('household.createFirst')}</a></div>
  </section>
{:else}
  {#if Prompt}<Prompt />{/if}
  <div class="search">
    <label class="visually-hidden" for="chore-search">{t('home.search')}</label>
    <input id="chore-search" type="search" autocomplete="off" placeholder={t('home.search')} value={q} oninput={(e) => setQ(e.currentTarget.value)} />
    {#if q}
      <button type="button" class="btn btn-quiet clear" aria-label={t('home.searchClear')} onclick={() => { setQ(''); document.getElementById('chore-search')?.focus(); }}>&times;</button>
    {/if}
  </div>
  {#if mineUseful}
    <div class="row toolbar">
      <div role="group" aria-label={t('home.whose')} class="seg">
        <button type="button" class="btn btn-quiet" aria-pressed={!showMine} onclick={() => setMine(false)}>{t('home.everyone')}</button>
        <button type="button" class="btn btn-quiet" aria-pressed={showMine} onclick={() => setMine(true)}>{t('home.mine')}</button>
      </div>
    </div>
  {/if}
  {#if areasOn && areas.length}
    <div role="group" aria-label={t('home.areas')} class="row chips">
      <button type="button" class="btn btn-quiet chip" aria-pressed={!area} onclick={() => (area = '')}>{t('home.allAreas')}</button>
      {#each areas as a (a.id)}
        <button type="button" class="btn btn-quiet chip" aria-pressed={area === a.id} onclick={() => (area = a.id)}>{a.name}</button>
      {/each}
    </div>
  {/if}

  <div aria-live="polite"><Alert message={err || doneErr} /></div>

  {#snippet item(c: Chore)}
    <ChoreRow
      chore={c}
      area={areaName(c.areaId)}
      names={who(c)}
      {everyone}
      turn={turnName(c)}
      ondone={canEdit && !archived && c.status !== 'paused' && c.status !== 'none' ? () => done(c) : undefined}
    />
  {/snippet}

  {#if !loaded}
    <p role="status" class="muted">{t('common.loading')}</p>
  {:else if archived}
    <p class="archive-link"><button type="button" class="linkish" onclick={() => (archived = false)}><span aria-hidden="true">&lsaquo;</span> {t('home.backToCurrent')}</button></p>
    <section class="card mt-md">
      <h2>{t('home.archived')}</h2>
      {#if visible.length}<ul class="list">{#each visible as c (c.id)}{@render item(c)}{/each}</ul>{:else}<p class="muted">{t('home.empty.archived')}</p>{/if}
    </section>
  {:else if !scoped.length}
    <section class="card stack mt-md">
      <p>{showMine ? t('home.empty.mine') : t('home.empty.all')}</p>
      {#if canEdit}<div class="actions"><a class="btn" href={href('/chores/new')}>{t('chore.add')}</a></div>{/if}
    </section>
  {:else if needle && !visible.length}
    <p class="muted mt-md" role="status">{t('home.searchNone')}</p>
  {:else}
    <div class="groups">
      {#each groups as g (g.id)}
        {const items = $derived(visible.filter((c) => c.status === g.id).sort((a, b) => a.dueDate.localeCompare(b.dueDate)))}
        {#if items.length}
          <section class="card group" aria-labelledby="group-{g.id}">
            <h2 id="group-{g.id}">
              {t(g.title)}
              <span class="count muted">{t('home.count', { count: items.length })}</span>
            </h2>
            <ul class="list">{#each items as c (c.id)}{@render item(c)}{/each}</ul>
          </section>
        {:else}
          <!-- An empty group is one compact line, not a tall empty card. -->
          <section class="card group none" aria-labelledby="group-{g.id}">
            <h2 id="group-{g.id}">{t(g.title)}</h2>
            <p class="muted">{t(g.empty)}</p>
          </section>
        {/if}
      {/each}
      {#if rest.length}
        <section class="card group" aria-labelledby="group-rest">
          <h2 id="group-rest">{t('home.other')}</h2>
          <ul class="list">{#each rest as c (c.id)}{@render item(c)}{/each}</ul>
        </section>
      {/if}
    </div>
  {/if}
  <!-- Archived chores sit at the end, where people look once they have scrolled past the current ones. -->
  {#if loaded && !archived}
    <p class="archive-link end"><button type="button" class="linkish" onclick={() => (archived = true)}>{t('home.showArchived')}</button></p>
  {/if}
{/if}

<style>
  .archive-link {
    margin-block: var(--space) 0;
  }
  .archive-link.end {
    text-align: center;
  }
  .linkish {
    padding: 4px 0;
    min-block-size: var(--tap);
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .groups {
    display: grid;
    gap: var(--space);
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr));
    align-items: start; /* a short group stays short next to a long one */
    margin-block-start: var(--space);
  }
  .group {
    padding-block: 12px 4px;
  }
  .group :global(.list > li:first-child) {
    border-block-start: 1px solid var(--border);
  }
  .group.none {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 4px 12px;
    padding-block: 12px;
  }
  .group.none h2,
  .group.none p {
    margin: 0;
  }
  .group.none p {
    font-size: 0.875rem;
  }
  .group h2 {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    margin-block-end: 4px;
    font-size: 1.0625rem;
  }
  .count {
    font-size: 0.875rem;
    font-weight: 400;
  }
  .search {
    position: relative;
    margin-block-start: var(--space);
  }
  .search input {
    padding-inline-end: var(--tap);
  }
  .search input::-webkit-search-cancel-button {
    display: none;
  }
  .clear {
    position: absolute;
    inset-block-start: 0;
    inset-inline-end: 0;
    font-size: 1.5rem;
  }
  .toolbar {
    justify-content: space-between;
    margin-block: var(--space) 8px;
  }
  .seg {
    display: flex;
    gap: 4px;
  }
  .chips {
    margin-block-end: var(--space);
  }
  /* Phones: one horizontally scrolling row instead of several wrapped rows. */
  @media (max-width: 767px) {
    .chips {
      flex-wrap: nowrap;
      overflow-x: auto;
      scrollbar-width: none;
      padding-block: 2px; /* keep focus rings visible */
      padding-inline: 2px;
    }
    .chips :global(.chip) {
      flex: none;
    }
    /* Fade the far edge while there is more to scroll to. A scroll timeline is
       only active when the row overflows, so a row that fits gets no fade. */
    @supports (animation-timeline: scroll()) {
      .chips {
        --chips-fade: linear-gradient(to right, #000 calc(100% - 40px), transparent);
        animation: chips-fade linear both;
        animation-timeline: scroll(self inline);
      }
      :global([dir='rtl']) .chips {
        --chips-fade: linear-gradient(to left, #000 calc(100% - 40px), transparent);
      }
    }
  }
  @keyframes chips-fade {
    0%,
    95% {
      mask-image: var(--chips-fade);
    }
    100% {
      mask-image: none;
    }
  }
</style>
