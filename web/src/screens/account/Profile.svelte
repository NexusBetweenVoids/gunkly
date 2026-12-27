<script lang="ts">
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Field from '../../components/Field.svelte';
  import { api } from '../../lib/api';
  import { failure, fieldOf, focusInvalid, type Failure } from '../../lib/errors';
  import { available, languageName, locale, t, useLanguage, type Key } from '../../lib/i18n';
  import { localZone, zones } from '../../lib/zones';
  import { app, currentHousehold } from '../../lib/session.svelte';
  import { applyTheme, storedTheme, type Theme } from '../../lib/theme';
  import { toast } from '../../lib/toast.svelte';
  import type { Me } from '../../lib/types';

  const u = app.user!;
  let displayName = $state(u.displayName);
  let username = $state(u.username);
  let lang = $state(u.locale);
  let weekStart = $state(u.weekStart === null ? '' : String(u.weekStart));
  let timeZone = $state(u.timeZone ?? '');
  let theme = $state<Theme>(storedTheme());
  let busy = $state(false);
  let err = $state<Failure>({ code: '', message: '' });
  const on = (field: string) => (fieldOf(err) === field ? err.message : '');

  const themes: { v: Theme; k: Key }[] = [
    { v: 'system', k: 'theme.system' },
    { v: 'light', k: 'theme.light' },
    { v: 'dark', k: 'theme.dark' },
  ];
  // 2024-01-07 was a Sunday, so index 0 is Sunday (matches the API's 0-6).
  const days = Array.from({ length: 7 }, (_, i) =>
    new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(new Date(2024, 0, 7 + i)),
  );

  // The saved zone is always selectable, even if this browser's list lacks it.
  const zoneList = u.timeZone && !zones.includes(u.timeZone) ? [u.timeZone, ...zones] : zones;
  // The zone in effect: the chosen one, else the household's. No offer to switch to the zone already in use.
  const effectiveZone = $derived(timeZone || currentHousehold()?.timezone || '');

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const form = e.currentTarget as HTMLElement;
    busy = true;
    err = { code: '', message: '' };
    try {
      app.user = await api<Me>('PATCH', '/me', {
        displayName: displayName.trim(),
        ...(username.trim() !== app.user!.username ? { username: username.trim() } : {}),
        locale: lang,
        weekStart: weekStart === '' ? null : Number(weekStart),
        timeZone: timeZone === '' ? null : timeZone,
      });
      if (useLanguage(app.user.locale)) return; // reloads in the new language
      toast(t('common.saved'));
    } catch (x) {
      err = failure(x);
      focusInvalid(form);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card" aria-labelledby="a-profile">
  <h2 id="a-profile">{t('account.profile')}</h2>
  <form class="stack" onsubmit={save}>
    <Field label={t('field.displayName')} bind:value={displayName} required maxlength={100} autocomplete="name" error={on('displayName')} />
    <Field
      label={t('field.username')}
      hint={t('profile.usernameHint')}
      bind:value={username}
      error={on('username')}
      required
      autocomplete="username"
      autocapitalize="none"
      spellcheck="false"
    />
    <Field label={t('account.language')}>
      {#snippet children({ id })}
        <select {id} bind:value={lang}>
          <option value="">{t('account.browserDefault')}</option>
          {#each available as l (l)}<option value={l}>{languageName(l)}</option>{/each}
        </select>
      {/snippet}
    </Field>
    <Field label={t('account.weekStart')}>
      {#snippet children({ id })}
        <select {id} bind:value={weekStart}>
          <option value="">{t('account.languageDefault')}</option>
          {#each days as d, i (i)}<option value={String(i)}>{d}</option>{/each}
        </select>
      {/snippet}
    </Field>
    <Field label={t('account.timeZone')} hint={t('account.timeZoneHint')}>
      {#snippet children({ id, describedby })}
        <select {id} bind:value={timeZone} aria-describedby={describedby}>
          <option value="">{t('account.timeZoneHousehold')}</option>
          {#each zoneList as z (z)}<option value={z}>{z}</option>{/each}
        </select>
      {/snippet}
    </Field>
    {#if effectiveZone !== localZone && zoneList.includes(localZone)}
      <p class="hint zone-use"><button type="button" class="linkish" onclick={() => (timeZone = localZone)}>{t('account.timeZoneUseShort', { zone: localZone })}</button></p>
    {/if}
    {#if !fieldOf(err)}<Alert message={err.message} />{/if}
    <div><Button type="submit" {busy}>{t('common.save')}</Button></div>
  </form>
</section>

<!-- Appearance is stored in this browser and applies at once: no Save, so it gets its own card. -->
<section class="card" aria-labelledby="a-appearance">
  <h2 id="a-appearance">{t('account.theme')}</h2>
  <Field label={t('account.themeLabel')} hint={t('account.themeHintNow')}>
    {#snippet children({ id, describedby })}
      <select {id} bind:value={theme} aria-describedby={describedby} onchange={() => applyTheme(theme)}>
        {#each themes as x (x.v)}<option value={x.v}>{t(x.k)}</option>{/each}
      </select>
    {/snippet}
  </Field>
</section>

<style>
  .zone-use {
    margin-block-start: -8px;
  }
  .linkish {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
