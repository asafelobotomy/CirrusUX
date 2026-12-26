// Who committed what and when, across every repository (/api/git/activity):
// the Repositories page and the Git profile share one answer.
import { mode } from '../api.svelte';
import { now } from '../time.svelte';
import { getActivity, putMe } from './api';
import { dayIn, type GitActivity } from './people';

export const activity = $state<{ data: GitActivity | null; error: string }>({ data: null, error: '' });

export async function loadActivity(): Promise<void> {
  try {
    activity.data = await getActivity();
    activity.error = '';
  } catch (e) {
    activity.error = (e as Error).message;
  }
}

/** Says who you are on commits; everything counted as yours follows. */
export async function saveMe(name: string, emails: string[]): Promise<void> {
  await putMe({ name, emails });
  await loadActivity();
}

export const today = (): string => dayIn(now(), mode.tz);
/** What to call this person: the name they gave, or how they signed in. */
export const myName = (): string => activity.data?.me.name || mode.user || 'You';
