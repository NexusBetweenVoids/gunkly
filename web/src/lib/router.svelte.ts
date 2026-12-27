import { BASE, href, unbase } from './base';

// Tiny history router: reactive `route.path` (prefix-free) plus link interception.
export const route = $state({ path: unbase(location.pathname) });

const emit = (): void => {
  route.path = unbase(location.pathname);
};

/** Set by every navigation, cleared once the new page's title has taken the focus (lib/page). */
export const nav = { moved: false };

// A form with unsaved input asks before it is left: `leave` gets the way to go on.
let leave: ((go: () => void) => void) | null = null;
export function guardLeave(ask: typeof leave): void {
  leave = ask;
}

/** Whether a form on the page has input that is not saved. */
export const guarded = (): boolean => !!leave;

/** Do something other than navigating that would take the form away (switching household): asks first too. */
export function leaveFor(go: () => void): void {
  if (!leave) go();
  else
    leave(() => {
      leave = null;
      go();
    });
}

let prev = ''; // the path one step back in the history, '' when not known

/** `to` is a prefix-free app path with optional query. */
export function navigate(to: string, replace = false): void {
  if (to === unbase(location.pathname) + location.search) return;
  if (leave) {
    leave(() => {
      leave = null;
      navigate(to, replace);
    });
    return;
  }
  if (!replace) prev = route.path;
  nav.moved = true;
  history[replace ? 'replaceState' : 'pushState'](null, '', href(to));
  emit();
  window.scrollTo(0, 0);
}

/** Leave a form for `to` so that Back does not open the form again. */
export function returnTo(to: string): void {
  if (prev === to) history.back();
  else navigate(to, true);
}

addEventListener('popstate', () => {
  prev = '';
  if (leave && unbase(location.pathname) !== route.path) {
    // Already one step away: come back to the form, ask, and only then go.
    prev = unbase(location.pathname);
    history.pushState(null, '', href(route.path));
    leave(() => {
      leave = null;
      history.back();
    });
    return;
  }
  nav.moved = true;
  emit();
});

// Intercept plain left-clicks on same-origin links that aren't API, downloads or new tabs.
document.addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = (e.target as Element | null)?.closest('a');
  if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin) return;
  if (BASE && a.pathname !== BASE && !a.pathname.startsWith(`${BASE}/`)) return; // another app on this host
  const p = unbase(a.pathname);
  if (p.startsWith('/api/') || p.startsWith('/oauth/')) return;
  e.preventDefault();
  navigate(p + a.search);
});
