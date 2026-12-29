// App-wide UI state: routing, overlays, confirmations and toasts.
import { live } from './live.svelte';
import { now } from '../time.svelte';
import { mode } from '../api.svelte';
import { splitCode } from '../git/codes';

export type Route =
  | 'home' | 'chat' | 'models' | 'installed' | 'apps' | 'backups' | 'storage' | 'file-manager' | 'files'
  | 'resources' | 'git' | 'git-profile' | 'builds' | 'security' | 'accounts' | 'network' | 'terminal'
  | 'people' | 'my-sign-in' | 'updates' | 'logs' | 'activity' | 'notices' | 'settings' | 'connected-apps' | 'command-line' | 'theme-editor' | 'gallery' | 'setup';

/** Pages that moved: old addresses, in bookmarks and saved links, still work. */
const MOVED: Record<string, Route> = { services: 'installed', media: 'installed', changelog: 'activity' };

/** The page is the address's first part; the rest (ui.sub) is for the
 *  page itself, e.g. #/git/notes/commits. */
function routeFromHash(): Route {
  const r = location.hash.replace(/^#\/?/, '').split('/')[0];
  return MOVED[r] ?? ((r || 'home') as Route);
}

function subFromHash(): string {
  const h = location.hash.replace(/^#\/?/, '');
  const i = h.indexOf('/');
  return i < 0 ? '' : h.slice(i + 1);
}

export const ui = $state({
  route: routeFromHash(),
  sub: subFromHash(),
  paletteOpen: false,
  assistantOpen: false,
  /** The phone's sheet with every page. */
  menuOpen: false,
  editLayout: false,
  device: 'desktop' as Device,
  /** Layout used by the board: follows the board's own width, so opening
   *  the assistant panel on a laptop switches to the tablet layout. */
  boardDevice: 'desktop' as Device,
});

addEventListener('hashchange', () => {
  ui.route = routeFromHash();
  ui.sub = subFromHash();
  ui.menuOpen = false;
});

export function go(route: Route, sub = ''): void {
  location.hash = '/' + route + (sub ? '/' + sub : '');
}

// ---- device class, used for per-device layouts (PLAN §4.3) ----

export type Device = 'phone' | 'tablet' | 'desktop';
const phoneQ = matchMedia('(max-width: 639px)');
const tabletQ = matchMedia('(max-width: 1099px)');
const updateDevice = () => (ui.device = phoneQ.matches ? 'phone' : tabletQ.matches ? 'tablet' : 'desktop');
phoneQ.addEventListener('change', updateDevice);
tabletQ.addEventListener('change', updateDevice);
updateDevice();

/** True while the assistant panel covers the page (narrower than 1100px).
 *  The page behind is then inert; dialogs and the panel sit outside it. */
export const assistantModal = (): boolean => ui.assistantOpen && ui.device !== 'desktop';

// ---- confirmations: every action shows what runs and how to undo it ----

export interface Confirm {
  title: string;
  body: string;
  /** What happens, one line each, when a sentence isn't enough. */
  will?: string[];
  command: string;
  /** The command or action that takes it back. */
  undo?: string;
  /** What undoing means here, in words; without it the undo line is general. */
  undoNote?: string;
  /** Without an undo: what is left to do instead, in the place of the general line. */
  noUndo?: string;
  confirmLabel: string;
  danger?: boolean;
  /** When set, the user must type this word to confirm. */
  typed?: string;
  source?: 'assistant';
  /** A file the action writes, shown in full before confirming. */
  preview?: { file: string; content: string };
  run: () => void;
  changelog: string;
}

export const confirmState = $state<{ current: Confirm | null }>({ current: null });

export function ask(c: Confirm): void {
  confirmState.current = c;
}

/** What a model proposed says so in Activity: true while such an action is sent. */
let proposed = false;
export const suggestedQuery = (): string => (proposed ? '?suggested=1' : '');

export function runConfirmed(): void {
  const c = confirmState.current;
  if (!c) return;
  confirmState.current = null;
  proposed = c.source === 'assistant';
  try {
    c.run();
  } finally {
    proposed = false;
  }
  // Live, the gateway writes the changelog and the action reports back.
  if (mode.live) return;
  live.changelog.unshift({ at: now(), who: c.source === 'assistant' ? 'you (proposed by the assistant)' : 'you', what: c.changelog, undo: c.undo });
  toast(`${c.changelog}. Saved in Activity.`, 'ok');
}

// ---- toasts ----

export interface Toast { id: number; text: string; tone: 'ok' | 'info' | 'warn'; /** One thing to do about it, such as Undo. */ act?: { label: string; run: () => void } }
export const toasts = $state<Toast[]>([]);
let toastId = 0;

export function dismiss(id: number): void {
  const i = toasts.findIndex((t) => t.id === id);
  if (i >= 0) toasts.splice(i, 1);
}

export function toast(text: string, tone: Toast['tone'] = 'info', act?: Toast['act']): void {
  const id = ++toastId;
  toasts.push({ id, text, tone, act });
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, splitCode(text).code || act ? 12_000 : 4200); // time to read an error code, and to follow its link, or to undo
}
