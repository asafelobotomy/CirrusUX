// Opening an app from its tile or row: asleep, it asks to wake the server
// first; in the demo there is no server to open.
import { mode } from '../api.svelte';
import { addressOf, appHost, type AppTile } from '../apps';
import { confirmWake } from '../state/actions';
import { live } from '../state/live.svelte';
import { power } from '../state/power.svelte';
import { toast } from '../state/ui.svelte';

export type Tone = 'ok' | 'warn' | 'bad' | 'sleep' | 'info' | 'neutral';

export function appState(id: string): { tone: Tone; word: string } {
  if (power.state === 'unreachable') return { tone: 'warn', word: 'No reports' };
  if (power.state === 'waking') return { tone: 'info', word: 'Waking' };
  if (power.state === 'asleep') return { tone: 'sleep', word: 'Asleep' };
  const c = live.containers.find((x) => x.name === id);
  if (!c || c.health === 'exited') return { tone: 'bad', word: 'Stopped' };
  const part = live.containers.find((x) => x.name.startsWith(`${id}.`) && ['exited', 'unhealthy'].includes(x.health));
  if (part) return { tone: 'bad', word: part.health === 'exited' ? 'Partly stopped' : 'Partly not answering' };
  if (c.health === 'unhealthy') return { tone: 'bad', word: 'Not answering' };
  if (c.health === 'paused') return { tone: 'info', word: 'Paused' };
  return c.health === 'starting' ? { tone: 'warn', word: 'Starting' } : { tone: 'ok', word: 'Running' };
}

export const appUrl = (a: Pick<AppTile, 'https' | 'port' | 'url' | 'local'>): string => addressOf(a, appHost(mode, globalThis.location?.hostname ?? ''));

/** A tile's link: the app, or its page here when only the server can open it. */
export const tileLink = (a: AppTile): { href: string; target?: string; rel?: string } =>
  appUrl(a) ? { href: appUrl(a), target: '_blank', rel: 'noopener noreferrer' } : { href: `#/apps/${a.id}` };

export function openApp(e: MouseEvent, name: string): void {
  if ((e.currentTarget as HTMLElement).getAttribute('href')?.startsWith('#')) return;
  if (power.state === 'asleep') {
    e.preventDefault();
    if (mode.wake) return confirmWake();
    return toast(`${mode.server} is asleep, and waking isn't set up`, 'warn');
  }
  if (!mode.live) {
    e.preventDefault();
    toast(`Would open ${name} on ${mode.serverHost} (sample data)`, 'info');
  }
}
