// What a page has open (a repository, a build), for the breadcrumbs. The
// page sets it; leaving the page clears it.
import type { Crumb } from './nav';

export const inside = $state<{ path: Crumb[] }>({ path: [] });

/** Names what's open while the calling component is shown. */
export function useCrumbs(path: () => Crumb[]): void {
  $effect(() => {
    inside.path = path();
    return () => (inside.path = []);
  });
}
