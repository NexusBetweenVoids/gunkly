<script lang="ts">
  import { href } from '../lib/base';
  import Alert from '../components/Alert.svelte';
  import Button from '../components/Button.svelte';
  import ChoreRow from '../components/ChoreRow.svelte';
  import { api } from '../lib/api';
  import { completeChore } from '../lib/complete';
  import { addDays, fmt, parseYmd, today, weekStart, ymd } from '../lib/dates';
  import { failure } from '../lib/errors';
  import { t } from '../lib/i18n';
  import { pageTitle } from '../lib/page';
  import { app, currentHousehold } from '../lib/session.svelte';
  import { undone } from '../lib/toast.svelte';
  import type { Area, Chore, Member } from '../lib/types';

  type Entry = { choreId: string; name: string; dates: string[] };

  let view = $state<'month' | 'week'>('month');
  let sel = $state(today());
  let entries = $state<Entry[]>([]);
  let err = $state('');
  let doneErr = $state('');
  let focus = false;
  // The day list shows full chore rows (area, people, status, Done), so the
  // chores, areas and members are loaded alongside the calendar entries.
  let chores = $state<Chore[]>([]);
  let areas = $state<Area[]>([]);
  let members = $state<Member[]>([]);
  let version = $state(0); // bump to reload after a completion or an Undo

  const ws = weekStart();
  const dow = (s: string) => parseYmd(s).getUTCDay();
  const weekOf = (s: string) => addDays(s, -((dow(s) - ws + 7) % 7));
  const first = $derived(`${sel.slice(0, 8)}01`);
  const start = $derived(view === 'week' ? weekOf(sel) : weekOf(first));
  const rows = $derived.by(() => {
    if (view === 'week') return 1;
    const dim = new Date(Date.UTC(+sel.slice(0, 4), +sel.slice(5, 7), 0)).getUTCDate();
    return Math.ceil(((dow(first) - ws + 7) % 7 + dim) / 7);
  });
  const days = $derived(Array.from({ length: rows * 7 }, (_, i) => addDays(start, i)));
  const byDate = $derived.by(() => {
    const m: Record<string, Entry[]> = {};
    for (const e of entries) for (const d of e.dates) (m[d] ??= []).push(e);
    return m;
  });
  const heads = $derived(Array.from({ length: 7 }, (_, i) => addDays(weekOf('2024-01-03'), i)));
  const title = $derived(
    view === 'month'
      ? fmt(sel, { month: 'long', year: 'numeric' })
      : `${fmt(days[0], { dateStyle: 'medium' })} – ${fmt(days[6], { dateStyle: 'medium' })}`,
  );

  const from = $derived(days[0]);
  const to = $derived(days[days.length - 1]);
  const base = $derived(`/households/${app.hhId}`);
  const areasOn = $derived(!!currentHousehold()?.areasEnabled);
  const canEdit = $derived(currentHousehold()?.role !== 'guest');
  $effect(() => {
    const hh = app.hhId;
    void [version, undone.count];
    if (!hh) return;
    let late = false; // another month, week or household was opened meanwhile
    api<{ items: Entry[] }>('GET', `/households/${hh}/calendar?from=${from}&to=${to}`)
      .then((r) => late || ((entries = r.items), (err = '')))
      .catch((x) => late || (err = failure(x).message));
    return () => (late = true);
  });
  $effect(() => {
    const hh = app.hhId;
    void [version, undone.count];
    if (!hh) return;
    let late = false;
    Promise.all([
      api<Chore[]>('GET', `/households/${hh}/chores`),
      areasOn ? api<Area[]>('GET', `/households/${hh}/areas`) : Promise.resolve([] as Area[]),
      api<Member[]>('GET', `/households/${hh}/members`),
    ])
      .then((r) => late || ([chores, areas, members] = r))
      .catch((x) => late || (err = failure(x).message));
    return () => (late = true);
  });
  const byId = $derived(new Map(chores.map((c) => [c.id, c])));
  const areaName = (id: string | null) => (!areasOn ? '' : areas.find((a) => a.id === id)?.name ?? '');
  const memberName = (id: string | null) => members.find((m) => m.userId === id)?.displayName ?? '';
  const who = (c: Chore) => c.assignees.map(memberName).filter(Boolean);
  const everyone = $derived(members.map((m) => m.displayName));
  const turnName = (c: Chore) => (c.rotation && c.turnUserId ? memberName(c.turnUserId) : '');

  const completing = new Set<string>();
  async function done(c: Chore): Promise<void> {
    if (completing.has(c.id)) return; // tapped twice: the row stays until the list has loaded again
    completing.add(c.id);
    doneErr = '';
    try {
      await completeChore(base, c, (m) => (doneErr = m));
    } catch (x) {
      doneErr = failure(x).message;
    }
    completing.delete(c.id);
    version++;
  }
  $effect(() => {
    void [sel, days];
    if (focus) {
      focus = false;
      document.getElementById(`cal-${sel}`)?.focus();
    }
  });

  function shift(dir: number): void {
    if (view === 'week') sel = addDays(sel, 7 * dir);
    else sel = ymd(new Date(Date.UTC(+sel.slice(0, 4), +sel.slice(5, 7) - 1 + dir, 1)));
  }

  function key(e: KeyboardEvent): void {
    const col = (dow(sel) - ws + 7) % 7;
    const step: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7, Home: -col, End: 6 - col };
    const rtl = document.documentElement.dir === 'rtl';
    let n = step[e.key];
    if (rtl && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) n = -n;
    if (e.key === 'PageUp' || e.key === 'PageDown') {
      e.preventDefault();
      focus = true;
      shift(e.key === 'PageUp' ? -1 : 1);
    } else if (n !== undefined) {
      e.preventDefault();
      focus = true;
      sel = addDays(sel, n);
    }
  }
  const list = $derived(byDate[sel] ?? []);
</script>

<h1 class="visually-hidden" {@attach pageTitle(() => t('nav.calendar'))}>{t('nav.calendar')}</h1>
<div class="bar">
  <div class="nav">
    <Button variant="quiet" class="btn-icon" aria-label={t('calendar.prev')} onclick={() => shift(-1)}>&lsaquo;</Button>
    <h2 id="cal-title" aria-live="polite">{title}</h2>
    <Button variant="quiet" class="btn-icon" aria-label={t('calendar.next')} onclick={() => shift(1)}>&rsaquo;</Button>
  </div>
  <div class="ctl">
    <div role="group" aria-label={t('calendar.view')} class="seg">
      <button type="button" aria-pressed={view === 'month'} onclick={() => (view = 'month')}>{t('calendar.month')}</button>
      <button type="button" aria-pressed={view === 'week'} onclick={() => (view = 'week')}>{t('calendar.week')}</button>
    </div>
    <Button variant="quiet" class="today-btn" onclick={() => (sel = today())}>{t('home.dueToday')}</Button>
    <a class="feeds" href={href('/settings/household-connections')} aria-label={t('calendar.feeds')} title={t('calendar.feeds')}>{t('calendar.subscribe')}</a>
  </div>
</div>
<div aria-live="polite"><Alert message={err || doneErr} /></div>

<table role="grid" aria-labelledby="cal-title" aria-readonly="true" class={['cal', { week: view === 'week' }]}>
  <thead>
    <tr>{#each heads as d (d)}<th role="columnheader" scope="col" abbr={fmt(d, { weekday: 'long' })}>{fmt(d, { weekday: 'short' })}</th>{/each}</tr>
  </thead>
  <tbody>
    {#each { length: rows } as _, r (r)}
      <tr>
        {#each days.slice(r * 7, r * 7 + 7) as d (d)}
          {const n = $derived(byDate[d]?.length ?? 0)}
          {const late = $derived(n > 0 && d < today())}
          <td
            role="gridcell"
            id="cal-{d}"
            tabindex={d === sel ? 0 : -1}
            aria-selected={d === sel}
            aria-current={d === today() ? 'date' : undefined}
            class={{ out: view === 'month' && d.slice(0, 7) !== sel.slice(0, 7), sel: d === sel, today: d === today() }}
            onclick={() => (sel = d)}
            onkeydown={(e) => {
              key(e);
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                sel = d;
              }
            }}
          >
            <span class="num" aria-hidden="true">{+d.slice(8)}</span>
            <span class="visually-hidden">{fmt(d, { dateStyle: 'full' })}, {t('home.count', { count: n })}{#if late}, {t('home.overdue')}{/if}</span>
            {#if n}
              {#if view === 'week'}
                <ul aria-hidden="true">{#each byDate[d] as e (e.choreId)}<li class={{ late }}>{e.name}</li>{/each}</ul>
              {:else}
                <!-- Wide screens name the chores; phones have room for a number only. -->
                {const shown = $derived(n > 3 ? 2 : n)}
                <ul class="names" aria-hidden="true">
                  {#each byDate[d].slice(0, shown) as e (e.choreId)}<li class={{ late }}>{e.name}</li>{/each}
                  {#if n > shown}<li class="more">+{n - shown}</li>{/if}
                </ul>
                <span class={['pill', { late }]} aria-hidden="true">{n}</span>
              {/if}
            {/if}
          </td>
        {/each}
      </tr>
    {/each}
  </tbody>
</table>

<section class="card day mt-md" aria-labelledby="cal-day" aria-live="polite">
  <h2 id="cal-day">
    {fmt(sel, { weekday: 'long', day: 'numeric', month: 'long', year: sel.slice(0, 4) === today().slice(0, 4) ? undefined : 'numeric' })}
    {#if list.length}<span class="count muted">{t('home.count', { count: list.length })}</span>{/if}
  </h2>
  {#if list.length}
    <ul class="list">
      {#each list as e (e.choreId)}
        {const c = $derived(byId.get(e.choreId))}
        {#if c}
          <ChoreRow
            chore={c}
            due={sel}
            area={areaName(c.areaId)}
            names={who(c)}
            {everyone}
            turn={turnName(c)}
            ondone={canEdit && sel === c.dueDate && c.status !== 'paused' && c.status !== 'none' ? () => done(c) : undefined}
          />
        {:else}
          <li><a href={href(`/chores/${e.choreId}`)}>{e.name}</a></li>
        {/if}
      {/each}
    </ul>
  {:else}
    <p class="muted">{t('calendar.none')}</p>
  {/if}
</section>

<style>
  /* One toolbar: ‹ title › on the left, view switch, Today and the feeds link.
     On phones the controls drop to a second compact line under the title. */
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    margin-block-end: 12px;
  }
  .nav,
  .ctl {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .ctl {
    flex: 1;
    flex-wrap: wrap;
  }
  .nav h2 {
    margin: 0;
    font-size: 1.25rem;
    white-space: nowrap;
  }
  .seg {
    display: inline-flex;
    padding: 3px;
    border-radius: var(--radius);
    background: var(--surface-2);
  }
  .seg button {
    min-block-size: 38px;
    padding-inline: 14px;
    border: 0;
    border-radius: 9px;
    background: transparent;
    font-size: 0.9375rem;
    font-weight: 600;
    cursor: pointer;
  }
  .ctl :global(.today-btn) {
    padding-inline: 14px;
    font-size: 0.9375rem;
  }
  .seg button[aria-pressed='true'] {
    background: var(--surface);
    box-shadow: var(--shadow), 0 0 0 1px var(--text-2);
  }
  .feeds {
    margin-inline-start: auto;
    min-block-size: var(--tap);
    display: inline-flex;
    align-items: center;
    font-weight: 600;
    font-size: 0.9375rem;
  }
  @media (max-width: 767px) {
    .bar {
      flex-direction: column;
      align-items: stretch;
    }
    .nav h2 {
      flex: 1;
      text-align: center;
      font-size: 1.125rem;
      white-space: normal;
    }
  }
  @media (min-width: 768px) {
    .seg {
      margin-inline-start: auto;
    }
    .feeds {
      margin-inline-start: 8px;
    }
  }
  .day h2 {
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
    white-space: nowrap;
  }
  .day :global(.list > li:first-child) {
    border-block-start: 1px solid var(--border);
  }
  .cal {
    inline-size: 100%;
    table-layout: fixed;
    border-collapse: collapse;
    background: var(--surface);
    border-radius: var(--radius);
  }
  th {
    padding-block: 6px;
    font-size: 0.8125rem;
    color: var(--text-2);
  }
  td {
    border: 1px solid var(--border);
    min-block-size: 56px;
    padding: 4px;
    vertical-align: start;
    cursor: pointer;
    overflow: hidden;
  }
  .week td {
    min-block-size: 140px;
  }
  td.out {
    color: var(--text-2);
    background: var(--surface-2);
  }
  td.sel {
    outline: 3px solid var(--accent);
    outline-offset: -3px;
  }
  td:focus-visible {
    outline: 3px solid var(--focus);
    outline-offset: -3px;
  }
  td.today .num {
    background: var(--accent);
    color: var(--accent-text);
    border-radius: 999px;
    padding-inline: 6px;
    font-weight: 700;
  }
  .pill {
    display: inline-block;
    margin-inline-start: 4px;
    padding-inline: 6px;
    border-radius: 999px;
    border: 1px solid var(--border);
    font-size: 0.75rem;
    font-weight: 600;
  }
  /* Past days with chores still open: a filled warning badge (the screen
     reader text says "Overdue"). */
  .pill.late {
    background: var(--danger);
    border-color: var(--danger);
    color: var(--surface);
    font-weight: 700;
  }
  td li.late {
    color: var(--danger);
    font-weight: 600;
  }
  @media (min-width: 768px) {
    .cal:not(.week) td {
      block-size: 92px;
      vertical-align: top;
    }
    .cal:not(.week) .pill {
      display: none;
    }
  }
  /* Phones: every month row the same height, the count under the date. */
  @media (max-width: 767px) {
    .names {
      display: none;
    }
    .cal:not(.week) td {
      block-size: 52px;
      text-align: center;
      vertical-align: top;
    }
    .cal:not(.week) .num {
      display: inline-block;
    }
    .cal:not(.week) .pill {
      display: block;
      inline-size: fit-content;
      min-inline-size: 20px;
      margin-inline: auto;
      margin-block-start: 2px;
    }
  }
  td ul {
    list-style: none;
    margin: 4px 0 0;
    padding: 0;
    font-size: 0.75rem;
    display: grid;
    gap: 2px;
  }
  td li.more {
    background: none;
    color: var(--text-2);
  }
  td li {
    background: var(--surface-2);
    border-radius: 4px;
    padding-inline: 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
