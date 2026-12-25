<script lang="ts">
  // The single sign-on button as the administrator styled it: text, logo and colours per theme.
  // Colours travel as custom properties (set from script, so the CSP needs no inline styles).
  import { href } from '../lib/base';
  import { ink } from '../lib/contrast';
  import { t } from '../lib/i18n';
  import type { InstanceSso } from '../lib/types';

  type Props = {
    sso: InstanceSso;
    next?: string;
    primary?: boolean; // the main way to sign in on this page
    scheme?: 'light' | 'dark'; // admin preview: shown as in this theme, not a link
  };
  let { sso, next = '/', primary = false, scheme }: Props = $props();

  const b = $derived(sso.button);
  const label = $derived(b.label || (sso.name ? t('signIn.ssoNamed', { name: sso.name }) : t('signIn.sso')));
  // A background without a text colour gets black or white; dark falls back to light.
  const fg = $derived(b.text || (b.background && ink(b.background)));
  const dbg = $derived(b.darkBackground || b.background);
  const dfg = $derived(b.darkText || (b.darkBackground ? ink(b.darkBackground) : fg));
</script>

<svelte:element
  this={scheme ? 'span' : 'a'}
  class={['btn sso', scheme ?? '', { 'btn-quiet': !primary }]}
  href={scheme ? undefined : href(`/api/v1/auth/oidc/start?next=${encodeURIComponent(next)}`)}
  style:--l-bg={b.background || null}
  style:--l-fg={fg || null}
  style:--l-bd={b.border || null}
  style:--d-bg={dbg || null}
  style:--d-fg={dfg || null}
  style:--d-bd={b.darkBorder || b.border || null}
>
  {#if sso.logo}<img src={href('/api/v1' + sso.logo)} alt="" />{/if}
  <span>{label}</span>
</svelte:element>

<style>
  .sso {
    --c-bg: var(--l-bg);
    --c-fg: var(--l-fg);
    --c-bd: var(--l-bd);
    gap: 10px;
    background: var(--c-bg, var(--accent));
    color: var(--c-fg, var(--accent-text));
    box-shadow: inset 0 0 0 1px var(--c-bd, transparent);
  }
  .sso.btn-quiet {
    background: var(--c-bg, var(--surface-2));
    color: var(--c-fg, var(--text));
  }
  @media (prefers-color-scheme: dark) {
    :global(:root:not([data-theme='light'])) .sso:not(.light) {
      --c-bg: var(--d-bg);
      --c-fg: var(--d-fg);
      --c-bd: var(--d-bd);
    }
  }
  :global(:root[data-theme='dark']) .sso:not(.light),
  .sso.dark {
    --c-bg: var(--d-bg);
    --c-fg: var(--d-fg);
    --c-bd: var(--d-bd);
  }
  img {
    block-size: 22px;
    inline-size: auto;
    max-inline-size: 64px;
    object-fit: contain;
  }
</style>
