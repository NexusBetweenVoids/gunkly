<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import Alert from '../components/Alert.svelte';
  import Button from '../components/Button.svelte';
  import Field from '../components/Field.svelte';
  import { api } from '../lib/api';
  import { failure, fieldOf, focusInvalid, type Failure } from '../lib/errors';
  import { t } from '../lib/i18n';
  import { pageTitle } from '../lib/page';
  import { navigate } from '../lib/router.svelte';
  import { adopt, app } from '../lib/session.svelte';
  import type { SessionView } from '../lib/types';

  let code = $state('');
  let username = $state('');
  let email = $state('');
  let displayName = $state('');
  let password = $state('');
  let busy = $state(false);
  let err = $state<Failure>({ code: '', message: '' });
  const on = (field: string) => (fieldOf(err) === field ? err.message : '');
  const badCode = $derived(err.code === 'invalid_setup_code');

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const form = e.currentTarget as HTMLElement;
    busy = true;
    err = { code: '', message: '' };
    try {
      await adopt(
        await api<SessionView>('POST', '/setup', { code: code.trim(), username, email, displayName, password }),
      );
      navigate('/setup/guide', true);
    } catch (x) {
      err = failure(x);
      focusInvalid(form);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card narrow auth">
  <p class="logo-hero"><Logo size={72} /></p>
  <h1 {@attach pageTitle(() => t('setup.title'))}>{t('setup.title')}</h1>
  <p class="muted">{t('setup.intro')}</p>
  <form class="stack" onsubmit={submit}>
    <Field
      label={t('setup.code')}
      hint={t('setup.codeHint')}
      bind:value={code}
      error={badCode ? err.message : ''}
      autocomplete="off"
      spellcheck="false"
      required
    />
    <Field label={t('field.displayName')} bind:value={displayName} autocomplete="name" required maxlength={100} error={on('displayName')} />
    <Field
      label={t('field.username')}
      hint={t('field.usernameHint')}
      bind:value={username}
      error={on('username')}
      autocomplete="username"
      autocapitalize="none"
      spellcheck="false"
      required
    />
    <Field label={t('field.emailOptional')} type="email" bind:value={email} autocomplete="email" error={on('email')} />
    <Field
      label={t('field.password')}
      type="password"
      bind:value={password}
      autocomplete="new-password"
      hint={app.instance.minPasswordLength ? t('field.passwordHint', { n: app.instance.minPasswordLength }) : ''}
      required
      error={on('password')}
    />
    {#if !badCode && !fieldOf(err)}
      <Alert message={err.message} />
    {/if}
    <Button type="submit" {busy}>{t('setup.submit')}</Button>
  </form>
</section>
