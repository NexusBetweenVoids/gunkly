<script lang="ts">
  // How the single sign-on button looks, with a live preview in both themes. Text and colours are
  // saved with the form around this; the logo is uploaded at once.
  import Alert from '../../components/Alert.svelte';
  import Button from '../../components/Button.svelte';
  import Field from '../../components/Field.svelte';
  import SsoButton from '../../components/SsoButton.svelte';
  import { api } from '../../lib/api';
  import { contrast, ink } from '../../lib/contrast';
  import { failure } from '../../lib/errors';
  import { t } from '../../lib/i18n';
  import { withStepUp } from '../../lib/stepup.svelte';
  import type { SsoButtonLook } from '../../lib/types';

  let { look = $bindable(), logo = $bindable(), name, onlogo }: { look: SsoButtonLook; logo: string; name: string; onlogo: () => Promise<void> } = $props();
  let busy = $state(false);
  let err = $state('');
  let picker = $state<HTMLInputElement>();

  const HEX = /^#[0-9a-f]{6}$/;
  const ok = (v: string) => (HEX.test(v) ? v : ''); // half-typed colours do not reach the preview
  const shown = $derived({
    ...look,
    background: ok(look.background), text: ok(look.text), border: ok(look.border),
    darkBackground: ok(look.darkBackground), darkText: ok(look.darkText), darkBorder: ok(look.darkBorder),
  });
  // What each theme ends up with when text and background are both known (4.5:1, WCAG AA).
  const poor = (bg: string, fg: string) => !!bg && !!fg && contrast(bg, fg) < 4.5;
  const lightPoor = $derived(poor(shown.background, shown.text));
  const darkBg = $derived(shown.darkBackground || shown.background);
  const darkPoor = $derived(poor(darkBg, shown.darkText || (shown.darkBackground ? ink(shown.darkBackground) : shown.text)));

  type Key = 'background' | 'text' | 'border' | 'darkBackground' | 'darkText' | 'darkBorder';
  const light: { key: Key; label: string }[] = [
    { key: 'background', label: t('ssoLook.background') }, { key: 'text', label: t('ssoLook.text') }, { key: 'border', label: t('ssoLook.border') },
  ];
  const dark: { key: Key; label: string }[] = [
    { key: 'darkBackground', label: t('ssoLook.background') }, { key: 'darkText', label: t('ssoLook.text') }, { key: 'darkBorder', label: t('ssoLook.border') },
  ];

  async function change(fn: () => Promise<{ logo: string }>): Promise<void> {
    busy = true;
    err = '';
    try {
      logo = (await withStepUp(fn)).logo;
      await onlogo();
    } catch (x) {
      err = failure(x).message;
    } finally {
      busy = false;
    }
  }

  async function upload(file: File | undefined): Promise<void> {
    if (!file) return;
    let png: string;
    try {
      const { logoPng } = await import('../../lib/logo');
      png = await logoPng(file);
    } catch {
      err = t('err.logo_invalid');
      return;
    } finally {
      if (picker) picker.value = ''; // picking the same file again counts
    }
    await change(() => api('POST', '/admin/sso/logo', { png }));
  }
</script>

{#snippet colours(legend: string, list: { key: Key; label: string }[])}
  <fieldset class="plain-fieldset stack-sm">
    <legend class="label">{legend}</legend>
    <div class="colours">
      {#each list as c (c.key)}
        <Field label={c.label}>
          {#snippet children({ id })}
            <span class="colour">
              <input type="color" aria-label={t('ssoLook.pick', { what: `${legend}, ${c.label}` })} value={ok(look[c.key]) || '#808080'} class={{ unset: !look[c.key] }} oninput={(e) => (look[c.key] = e.currentTarget.value)} />
              <input {id} value={look[c.key]} oninput={(e) => (look[c.key] = e.currentTarget.value.trim().toLowerCase())} placeholder={t('ssoLook.default')} pattern={'#[0-9a-fA-F]{6}'} title="#rrggbb" maxlength={7} spellcheck="false" autocomplete="off" />
            </span>
          {/snippet}
        </Field>
      {/each}
    </div>
  </fieldset>
{/snippet}

<div class="stack" role="group" aria-labelledby="sso-look">
  <h3 id="sso-look">{t('ssoLook.title')}</h3>
  <div class="previews" aria-label={t('ssoLook.preview')} role="img">
    <div class="preview light"><SsoButton sso={{ name, button: shown, logo }} scheme="light" primary={look.first} /></div>
    <div class="preview dark"><SsoButton sso={{ name, button: shown, logo }} scheme="dark" primary={look.first} /></div>
  </div>
  <div aria-live="polite">
    {#if lightPoor}<p class="error-text">{t('ssoLook.poorLight')}</p>{/if}
    {#if darkPoor}<p class="error-text">{t('ssoLook.poorDark')}</p>{/if}
  </div>
  <Field label={t('ssoLook.label')} hint={t('ssoLook.labelHint')} bind:value={look.label} maxlength={60} />
  <div class="stack-sm">
    <span class="label">{t('ssoLook.logo')}</span>
    <input bind:this={picker} hidden type="file" accept="image/*" onchange={(e) => upload(e.currentTarget.files?.[0])} />
    <div class="row">
      <Button variant="quiet" {busy} onclick={() => picker?.click()}>{logo ? t('ssoLook.logoReplace') : t('ssoLook.logoAdd')}</Button>
      {#if logo}<Button variant="quiet" {busy} onclick={() => change(() => api('DELETE', '/admin/sso/logo'))}>{t('ssoLook.logoRemove')}</Button>{/if}
    </div>
    <p class="hint">{t('ssoLook.logoHint')}</p>
    <Alert message={err} />
  </div>
  {@render colours(t('ssoLook.light'), light)}
  {@render colours(t('ssoLook.dark'), dark)}
  <p class="hint">{t('ssoLook.coloursHint')}</p>
  <label class="check"><input type="checkbox" bind:checked={look.first} />{t('ssoLook.first')}</label>
</div>

<style>
  .previews,
  .colours {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr));
    gap: 8px;
  }
  .previews {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
  }
  .preview {
    display: grid;
    padding: var(--space);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }
  /* Each preview keeps its own theme: the tokens the button uses, as in app.css. */
  .light {
    --surface: #ffffff;
    --surface-2: #ece4d6;
    --text: #1f2b31;
    --accent: #345461;
    --accent-text: #ffffff;
  }
  .dark {
    --surface: #2f383f;
    --surface-2: #38424a;
    --text: #f1ede6;
    --accent: #8fcdb4;
    --accent-text: #1f2b31;
  }
  .colour {
    display: flex;
    gap: 8px;
  }
  .colour input[type='color'] {
    flex: none;
    inline-size: var(--tap);
    block-size: var(--tap);
    padding: 4px;
  }
  .colour input:not([type='color']) {
    flex: 1;
    min-inline-size: 0;
  }
  .unset {
    opacity: 0.4;
  }
</style>
