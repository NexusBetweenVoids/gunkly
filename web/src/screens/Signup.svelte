<script lang="ts">
  import { href } from '../lib/base';
  import Alert from '../components/Alert.svelte';
  import Button from '../components/Button.svelte';
  import Field from '../components/Field.svelte';
  import LegalLinks from '../components/LegalLinks.svelte';
  import { api } from '../lib/api';
  import { failure, fieldOf, focusInvalid, type Failure } from '../lib/errors';
  import { locale, t } from '../lib/i18n';
  import { pageTitle } from '../lib/page';
  import { solveChallenge, type Solution } from '../lib/pow';
  import { navigate } from '../lib/router.svelte';
  import { adopt, app } from '../lib/session.svelte';
  import type { SessionView } from '../lib/types';

  let displayName = $state('');
  let username = $state('');
  let email = $state('');
  let password = $state('');
  let busy = $state(false);
  let sent = $state(false); // hosted: nobody is signed in until the address is confirmed
  let percent = $state(-1); // -1: not solving
  let err = $state<Failure>({ code: '', message: '' });
  const on = (field: string) => (fieldOf(err) === field ? err.message : '');

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const form = e.currentTarget as HTMLElement;
    busy = true;
    err = { code: '', message: '' };
    try {
      let pow: Solution | undefined;
      if (app.instance.requirePow) {
        percent = 0;
        pow = await solveChallenge((f) => (percent = Math.floor(f * 100)));
      }
      const s = await api<SessionView | { accepted: true }>('POST', '/signup', { username, email, displayName, password, locale, pow });
      if ('accepted' in s) {
        sent = true;
      } else {
        await adopt(s);
        navigate('/welcome', true);
      }
    } catch (x) {
      err = failure(x);
      focusInvalid(form);
    } finally {
      busy = false;
      percent = -1;
    }
  }
</script>

<section class="card narrow auth">
  <h1 {@attach pageTitle(() => t('signIn.createAccount'))}>{t('signIn.createAccount')}{#if app.instance.hostedMode}
    <span class="badge beta" data-testid="beta-badge">{t('hosted.beta')}</span>{/if}</h1>
  {#if !app.instance.openSignup}
    <p class="muted">{t('signup.closed')}</p>
    <p><a href={href('/signin')}>{t('signIn.title')}</a></p>
  {:else if sent}
    <p role="status">{t('signup.checkEmail')}</p>
    <p class="muted">{t('signup.checkEmailHint')}</p>
    <p><a href={href('/signin')}>{t('signIn.title')}</a></p>
  {:else}
    <p class="muted">{t('signup.intro')}</p>
    <form class="stack" onsubmit={submit}>
      <Field label={t('field.displayName')} bind:value={displayName} autocomplete="name" required maxlength={100} error={on('displayName')} />
      {#if !app.instance.hostedMode}
        <!-- Hosted: no username here, so sign-up can't tell which ones exist; one is made up and can be changed in Profile. -->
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
      {/if}
      <Field
        label={app.instance.hostedMode ? t('field.email') : t('field.emailOptional')}
        hint={app.instance.hostedMode ? t('field.emailHint') : app.instance.emailEnabled ? t('field.emailOptionalHint') : ''}
        type="email"
        bind:value={email}
        error={on('email')}
        autocomplete="email"
        required={app.instance.hostedMode}
      />
      <Field
        label={t('field.password')}
        type="password"
        bind:value={password}
        autocomplete="new-password"
        hint={app.instance.minPasswordLength ? t('field.passwordHint', { n: app.instance.minPasswordLength }) : ''}
        required
        error={on('password')}
      />
      {#if !fieldOf(err)}<Alert message={err.message} />{/if}
      <!-- Proof-of-work progress: a live region kept out of the layout until it has something to say. -->
      <p class={['muted', { 'visually-hidden': percent < 0 }]} role="status" aria-live="polite">
        {#if percent >= 0}{t('signup.working')} {t('signup.progress', { percent })}{/if}
      </p>
      <LegalLinks agree />
      <Button type="submit" {busy}>{t('signup.submit')}</Button>
    </form>
    <p class="muted">{t('invite.haveAccount')} <a href={href('/signin')}>{t('signIn.title')}</a></p>
  {/if}
</section>
