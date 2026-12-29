// The open terminals, one per tab. They belong to the panel, not to the
// Terminal page, so going to another page and back finds them as they were.
import { tick } from 'svelte';
import { api, ApiError, mode } from '../api.svelte';
import { activeTheme, effectiveAccent, settings } from '../state/settings.svelte';
import { keyRefused } from './hints';
import { inputQueue } from './input';
import { withModifiers } from './keys';
import { schemeById } from './schemes';
import { makeScreen, type Screen, type ScreenEvents } from './screen';
import { Stream } from './stream';

export type Kind = 'ssh' | 'sftp';

export interface Tab {
  key: number;
  id: string;
  user: string;
  kind: Kind;
  started: number;
  state: 'connecting' | 'open' | 'lost' | 'elsewhere' | 'ended';
  title: string;
  error: string;
  /** It ended with sshd refusing the panel's key. */
  noKey: boolean;
  /** Something came out, or the bell rang, while another tab was in front. */
  news: '' | 'output' | 'bell';
}

export const terms = $state({
  tabs: [] as Tab[], at: 0, max: 4, ready: false, found: { at: 0, of: 0 },
  /** The gateway's own key; why Files (sftp) is off, if it is; and whether ssh goes to the server itself. */
  panelKey: '', sftpOff: '', sameHost: true,
});
export const current = (): Tab | undefined => terms.tabs.find((t) => t.key === terms.at);

/** Ctrl and Alt tapped on the key row: they hold for the next key. */
export const held = $state({ ctrl: false, alt: false });
function modified(d: string): string {
  if (!held.ctrl && !held.alt) return d;
  const out = withModifiers(d, held.ctrl, held.alt);
  held.ctrl = held.alt = false;
  return out;
}

/** What the page does for a terminal: keys, pastes, links and the clipboard. */
export type PageEvents = Pick<ScreenEvents, 'key' | 'paste' | 'link' | 'selected' | 'copy'>;
let page: PageEvents | null = null;
let host: HTMLElement | null = null;

interface Behind { screen: Screen; stream: Stream | null; send: (d: string | Uint8Array) => void }
const behind = new Map<number, Behind>();
export const screenOf = (key: number): Screen | undefined => behind.get(key)?.screen;

const H = { 'X-Cirrus-Request': '1' };
const view = crypto.getRandomValues(new Uint32Array(2)).join('-');
const enc = new TextEncoder();
let seq = 0;

export const scheme = () => {
  const t = activeTheme();
  return schemeById(settings.terminal.scheme, t, effectiveAccent(t).color);
};

function resize(tab: Tab): void {
  const s = screenOf(tab.key)?.term;
  if (!s || !tab.id || tab.state === 'ended') return;
  void fetch(`/api/terminal/${tab.id}/resize`, { method: 'POST', headers: { ...H, 'Content-Type': 'application/json' }, body: JSON.stringify({ cols: s.cols, rows: s.rows }) }).catch(() => undefined);
}

async function add(t: Pick<Tab, 'id' | 'user' | 'kind' | 'started'>): Promise<Tab> {
  terms.tabs.push({ ...t, key: ++seq, state: 'connecting', title: '', error: '', noKey: false, news: '' });
  const tab = terms.tabs.at(-1)!;
  const screen = await makeScreen($state.snapshot(settings.terminal), scheme(), {
    typed: (d) => {
      if (tab.state === 'ended') {
        if (d === '\r') void again(tab); // Enter in an ended terminal starts it again
      } else b.send(typeof d === 'string' ? modified(d) : d);
    },
    size: () => resize(tab),
    title: (x) => (tab.title = x.slice(0, 80)),
    bell: () => { if (terms.at !== tab.key) tab.news = 'bell'; },
    found: (at, of) => { if (terms.at === tab.key) terms.found = { at, of }; },
    key: (e) => page?.key(e) ?? false,
    paste: (x) => page?.paste(x),
    link: (u, plain) => page?.link(u, plain),
    selected: (x) => page?.selected(x),
    copy: (x) => page?.copy(x),
  });
  const push = inputQueue((body) => fetch(`/api/terminal/${tab.id}/input`, { method: 'POST', headers: H, body: body as BodyInit })
    .catch(() => b.stream?.retry())); // the line is cut: find out now, not when the browser does
  const b: Behind = { screen, stream: null, send: (d) => push(typeof d === 'string' ? enc.encode(d) : d) };
  behind.set(tab.key, b);
  return tab;
}

/** Reads a tab's output until the session ends or the page lets go. */
async function follow(tab: Tab, how: { take?: boolean; fresh?: boolean } = {}): Promise<void> {
  const b = behind.get(tab.key);
  if (!b || !host) return; // arrive() starts it when the page is back
  b.stream?.stop();
  const at = b.stream?.at ?? 0;
  const { id } = tab;
  let first = true;
  let lost: ReturnType<typeof setTimeout> | undefined;
  const stream = new Stream({
    get: (from, take, signal) => fetch(`/api/terminal/${id}/output?view=${view}&from=${from}${take ? '&take=1' : ''}`, { headers: H, signal, cache: 'no-store' }),
    data: async (bytes, old) => {
      if (!old && terms.at !== tab.key && !tab.news) tab.news = 'output';
      await b.screen.write(bytes, old);
    },
    gap: () => {
      b.screen.term.reset();
      first = true;
    },
    state: (s) => {
      clearTimeout(lost);
      // A line that is back within a moment isn't worth a word: Firefox cuts
      // it over and over in a tab that came from a public website.
      if (s === 'lost' && tab.state === 'open') {
        lost = setTimeout(() => { if (b.stream === stream && tab.state === 'open') tab.state = 'lost'; }, 1500);
        return;
      }
      tab.state = s;
      if (s === 'open' && first) resize(tab);
      first = false;
    },
  });
  stream.at = at;
  b.stream = stream;
  const end = await stream.run(how);
  clearTimeout(lost);
  if (b.stream !== stream || end.why === 'stopped') return;
  if (end.why === 'elsewhere') {
    tab.state = 'elsewhere';
    return;
  }
  tab.state = 'ended';
  tab.id = '';
  if (end.why === 'refused') tab.error = end.message;
  tab.noKey = keyRefused(b.screen.text());
  void b.screen.write('\x1b[0m\r\n\x1b[2m[session ended, press Enter to connect again]\x1b[0m\r\n');
}

async function start(tab: Tab): Promise<void> {
  const b = behind.get(tab.key)!;
  tab.state = 'connecting';
  tab.error = tab.title = '';
  tab.noKey = false;
  const { cols, rows } = b.screen.term;
  try {
    const { id } = await api<{ id: string }>('/api/terminal', { method: 'POST', body: JSON.stringify({ user: tab.user, kind: tab.kind, cols, rows }) });
    if (!behind.has(tab.key)) { // closed while it was connecting
      void end(id);
      return;
    }
    tab.id = id;
    tab.started = Date.now();
    b.stream = null;
    void follow(tab, { fresh: true });
  } catch (e) {
    tab.state = 'ended';
    tab.error = e instanceof ApiError ? e.message : "Can't reach the gateway. Try again.";
  }
}

export async function openTab(user: string, kind: Kind): Promise<void> {
  const tab = await add({ id: '', user, kind, started: Date.now() });
  await select(tab.key); // on the page first, so the shell starts at the right size
  await start(tab);
}

export async function again(tab: Tab): Promise<void> {
  if (tab.state === 'ended') await start(tab);
}

export function takeOver(tab: Tab): void {
  tab.state = 'connecting';
  void follow(tab, { take: true });
}

const end = (id: string) => fetch(`/api/terminal/${id}`, { method: 'DELETE', headers: H, keepalive: true }).catch(() => undefined);

export function closeTab(tab: Tab): void {
  const b = behind.get(tab.key);
  behind.delete(tab.key);
  b?.stream?.stop();
  if (tab.id) void end(tab.id);
  b?.screen.dispose();
  const i = terms.tabs.findIndex((t) => t.key === tab.key);
  terms.tabs.splice(i, 1);
  if (terms.at === tab.key) void select((terms.tabs[i] ?? terms.tabs.at(-1))?.key ?? 0);
}

/** Puts a tab in front; 0 is the form that opens a new one. */
export async function select(key: number): Promise<void> {
  if (terms.at !== key) screenOf(terms.at)?.hide();
  terms.at = key;
  terms.found = { at: 0, of: 0 };
  const tab = current();
  if (tab) tab.news = '';
  await tick(); // its box is shown before xterm.js measures it
  if (host && terms.at === key) mount(host);
}

export function step(by: 1 | -1): void {
  const n = terms.tabs.length;
  if (n) void select(terms.tabs[(terms.tabs.findIndex((t) => t.key === terms.at) + by + n) % n].key);
}

function mount(el: HTMLElement): void {
  const s = screenOf(terms.at);
  if (!s) return;
  s.look($state.snapshot(settings.terminal), scheme());
  s.show(el);
  s.term.focus();
}

/** The page is open: its terminals read on. Returns what to do on leaving. */
export function arrive(el: HTMLElement, on: PageEvents): () => void {
  host = el;
  page = on;
  mount(el);
  for (const t of terms.tabs) if (t.id && t.state !== 'elsewhere') void follow(t);
  const retry = () => { for (const b of behind.values()) b.stream?.retry(); };
  addEventListener('online', retry);
  // A reload or a closed window lets go at once, so the next page can have
  // the sessions. A page the browser kept (Back) reads on.
  const gone = () => { for (const b of behind.values()) b.stream?.stop(); };
  const back = (e: PageTransitionEvent) => {
    if (e.persisted) for (const t of terms.tabs) if (t.id && t.state !== 'elsewhere') void follow(t);
  };
  addEventListener('pagehide', gone);
  addEventListener('pageshow', back);
  return () => {
    removeEventListener('online', retry);
    removeEventListener('pagehide', gone);
    removeEventListener('pageshow', back);
    screenOf(terms.at)?.hide();
    host = page = null;
    // Nobody is looking: the idle limit counts from now.
    gone();
  };
}

/** Finds the sessions this person still has: after a reload, or on another device. */
export async function restore(): Promise<void> {
  if (!mode.live) return;
  try {
    const info = await api<{ max: number; publicKey?: string; sftpOff?: string; sameHost?: boolean; sessions: { id: string; user: string; kind: Kind; started: string }[] }>('/api/terminal', { headers: H });
    terms.max = info.max;
    terms.panelKey = info.publicKey ?? '';
    terms.sftpOff = info.sftpOff ?? '';
    terms.sameHost = info.sameHost ?? true;
    for (const s of info.sessions) {
      if (terms.tabs.some((t) => t.id === s.id)) continue;
      const tab = await add({ id: s.id, user: s.user, kind: s.kind, started: Date.parse(s.started) });
      if (!terms.at) await select(tab.key);
      void follow(tab);
    }
  } catch (e) {
    console.warn("Couldn't list open terminals", e);
  }
  terms.ready = true;
}

/** Applies changed preferences or a changed panel theme to every terminal. */
export function restyle(): void {
  const p = $state.snapshot(settings.terminal);
  const s = scheme();
  for (const b of behind.values()) b.screen.look(p, s);
}

export const type = (tab: Tab, data: string): void => behind.get(tab.key)?.send(modified(data));
