<script lang="ts">
  import { href } from '../lib/base';
  import { t } from '../lib/i18n';
  import { pageTitle } from '../lib/page';
</script>

<h1 {@attach pageTitle(() => t('notFound.title'))}>{t('notFound.title')}</h1>
<p><a class="btn btn-quiet" href={href('/')}>{t('notFound.back')}</a></p>
