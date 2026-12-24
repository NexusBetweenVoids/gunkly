<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  type Props = HTMLButtonAttributes & {
    variant?: 'primary' | 'quiet' | 'danger';
    busy?: boolean;
    children: Snippet;
  };
  let { variant = 'primary', busy = false, type = 'button', class: cls = '', children, onclick, ...rest }: Props = $props();
  // While busy the button does nothing but keeps the keyboard focus, which `disabled` would drop.
  const click: typeof onclick = (e) => {
    if (busy) e.preventDefault();
    else onclick?.(e);
  };
</script>

<button
  {type}
  class="btn {cls}"
  class:btn-quiet={variant === 'quiet'}
  class:btn-danger={variant === 'danger'}
  aria-busy={busy || undefined}
  aria-disabled={busy || undefined}
  onclick={click}
  {...rest}
>
  {@render children()}
</button>
