// What the Terminal page's shortcuts and buttons do.
import { settings } from '../state/settings.svelte';
import { toast, ui } from '../state/ui.svelte';
import { combo, shortcutFor, type Shortcut } from './keys';
import { runsAtOnce } from './paste';
import { clampSize, TERM_DEFAULTS } from './prefs';
import { pasteInto } from './screen';
import { mode } from '../api.svelte';
import { closeTab, current, openTab, screenOf, select, step, terms, type PageEvents, type Tab } from './sessions.svelte';

export const view = $state({
  find: false, look: false, saved: false, full: false,
  /** Something to decide first: a paste that would run, a link to open. */
  asking: null as { title: string; text: string; yes: string; run: () => void; /** A sentence, not something to read letter by letter. */ plain?: boolean } | null,
});

const screen = () => screenOf(terms.at);

export async function copyText(text: string): Promise<void> {
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    toast("The browser didn't allow copying.", 'warn');
  }
}

function copy(): void {
  const t = screen()?.term;
  if (!t?.hasSelection()) return;
  void copyText(t.getSelection());
  t.clearSelection();
}

export function paste(text: string): void {
  const s = screen();
  if (!s || !text) return;
  const put = () => { pasteInto(s, text); s.term.focus(); };
  if (!settings.terminal.askPaste || !runsAtOnce(text, s.term.modes.bracketedPasteMode)) return put();
  view.asking = { title: 'Paste and run?', text, yes: 'Paste', run: put };
}

async function pasteClipboard(): Promise<void> {
  try {
    paste(await navigator.clipboard.readText());
  } catch {
    toast('The browser kept the clipboard to itself. Press Ctrl+V instead.', 'warn');
  }
}

/** Ends a tab's session and closes it, asking first while the session runs. */
export function askClose(tab: Tab): void {
  if (tab.state === 'ended' || !tab.id) return closeTab(tab);
  const what = tab.kind === 'sftp' ? 'file session' : 'shell';
  view.asking = {
    title: 'End this session?',
    text: `${tab.user}'s ${what} on ${mode.server} is still open. Ending it stops whatever is running in it.`,
    yes: 'End session',
    plain: true,
    run: () => closeTab(tab),
  };
}

export function newTab(): void {
  const t = current();
  const running = terms.tabs.filter((x) => x.state !== 'ended').length;
  if (running >= terms.max) toast(`${terms.max} terminals are open. End one first.`, 'warn');
  else if (t) void openTab(t.user, t.kind);
}

/** Full screen: over the panel, and over the browser too where it can then
 *  hand the page Ctrl+W, Ctrl+T and Esc. Elsewhere Esc would leave it. */
export function fullScreen(on = !view.full): void {
  view.full = on;
  const kb = (navigator as { keyboard?: { lock?: (k: string[]) => Promise<void>; unlock?: () => void } }).keyboard;
  if (on && kb?.lock) {
    void document.documentElement.requestFullscreen?.()
      .then(() => kb.lock?.(['Escape', 'KeyW', 'KeyT', 'KeyN', 'KeyR', 'Tab']))
      .catch(() => undefined);
  } else if (!on && document.fullscreenElement) {
    kb?.unlock?.();
    void document.exitFullscreen().catch(() => undefined);
  }
  screen()?.term.focus();
}

export function saveOutput(): void {
  const t = current();
  const s = screen();
  if (!t || !s) return;
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([s.text()], { type: 'text/plain' }));
  a.download = `terminal-${t.user}-${new Date().toISOString().slice(0, 16).replace(/[:T]/g, '-')}.txt`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
}

const size = (n: number) => void (settings.terminal.size = clampSize(n));

export const DO: Record<Shortcut, () => void> = {
  copy,
  paste: () => void pasteClipboard(),
  find: () => { if (current()) view.find = true; },
  new: newTab,
  close: () => { const t = current(); if (t) askClose(t); },
  next: () => step(1),
  prev: () => step(-1),
  saved: () => (view.saved = true),
  clear: () => screen()?.term.clear(),
  full: () => fullScreen(),
  bigger: () => size(settings.terminal.size + 1),
  smaller: () => size(settings.terminal.size - 1),
  reset: () => size(TERM_DEFAULTS.size),
};

/** True when the key was the page's; every other one is the shell's. */
export function key(e: KeyboardEvent): boolean {
  const c = combo(e);
  const t = screen()?.term;
  const inTerm = !!t?.element?.contains(e.target as Node);
  if (inTerm && t && settings.terminal.easyCopy) {
    if (c === 'Ctrl+C' && t.hasSelection()) {
      e.preventDefault();
      copy();
      return true;
    }
    // The browser pastes by itself, without asking to read the clipboard.
    if (c === 'Ctrl+V' && t.buffer.active.type === 'normal') return true;
  }
  const id = shortcutFor(e, settings.terminal.keys);
  if (!id) return false;
  if (id === 'paste' && c === 'Ctrl+Shift+V' && inTerm) return true; // here too
  e.preventDefault();
  if (!e.repeat || ['bigger', 'smaller', 'next', 'prev'].includes(id)) DO[id]();
  return true;
}

export const events: PageEvents = {
  key,
  paste,
  selected: (x) => { if (settings.terminal.copySelect) void copyText(x); },
  copy: (x) => { if (settings.terminal.programCopy) void copyText(x); },
  link: (url, plain) => {
    const open = () => void window.open(url, '_blank', 'noopener,noreferrer');
    // Its text may name another place than it leads to.
    if (plain) open();
    else view.asking = { title: 'Open this link?', text: url, yes: 'Open', run: open };
  },
};

/** #/terminal/<kind>/<user>, from the Accounts and File transfer pages:
 *  that account's open terminal, or the form filled in for it. */
export function fromAddress(): { kind: 'ssh' | 'sftp'; user: string } {
  const [kind, user = ''] = ui.sub.split('/');
  const want = { kind: kind === 'sftp' ? 'sftp' as const : 'ssh' as const, user };
  if (user) void select(terms.tabs.find((t) => t.user === user && t.kind === want.kind)?.key ?? 0);
  return want;
}
