<script lang="ts">
  // The hosted service (home.gunkly.app) is in beta; self-hosted instances never show this.
  import { t } from '../lib/i18n';
  import { app } from '../lib/session.svelte';
</script>

{#if app.instance.hostedMode}<span class="badge beta" data-testid="beta-badge">{t('hosted.beta')}</span>{/if}
