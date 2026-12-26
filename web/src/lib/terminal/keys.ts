// The Terminal page's own shortcuts. Every other key goes to the shell, so
// the defaults are ones shells leave alone and browsers let a page have.

export const SHORTCUTS = [
  { id: 'copy', name: 'Copy', keys: 'Ctrl+Shift+C' },
  { id: 'paste', name: 'Paste', keys: 'Ctrl+Shift+V' },
  { id: 'find', name: 'Find', keys: 'Ctrl+Shift+F' },
  { id: 'new', name: 'New terminal', keys: 'Ctrl+Shift+E' },
  { id: 'close', name: 'End session', keys: 'Ctrl+Shift+X' },
  { id: 'next', name: 'Next terminal', keys: 'Ctrl+Shift+Right' },
  { id: 'prev', name: 'Previous terminal', keys: 'Ctrl+Shift+Left' },
  { id: 'saved', name: 'Saved commands', keys: 'Ctrl+Shift+S' },
  { id: 'clear', name: 'Clear', keys: 'Ctrl+Shift+L' },
  { id: 'full', name: 'Full screen', keys: 'Ctrl+Shift+Enter' },
  { id: 'bigger', name: 'Bigger text', keys: 'Ctrl+=' },
  { id: 'smaller', name: 'Smaller text', keys: 'Ctrl+-' },
  { id: 'reset', name: 'Normal text size', keys: 'Ctrl+0' },
] as const;

export type Shortcut = (typeof SHORTCUTS)[number]['id'];

export interface KeyPress {
  key: string; code: string;
  ctrlKey: boolean; shiftKey: boolean; altKey: boolean; metaKey: boolean;
  getModifierState?: (k: string) => boolean;
}

const NAMED: Record<string, string> = { ArrowLeft: 'Left', ArrowRight: 'Right', ArrowUp: 'Up', ArrowDown: 'Down', ' ': 'Space', Escape: 'Esc' };

/** A key press as it is written: "Ctrl+Shift+F". Null for a modifier alone,
 *  and for AltGr, which types characters. */
export function combo(e: KeyPress): string | null {
  if (['Control', 'Shift', 'Alt', 'Meta', 'AltGraph', 'Dead', 'Process', 'Unidentified'].includes(e.key) || e.getModifierState?.('AltGraph')) return null;
  let key = NAMED[e.key] ?? e.key;
  let shift = e.shiftKey;
  const digit = /^(?:Digit|Numpad)(\d)$/.exec(e.code);
  if (digit) key = digit[1];
  else if (key === '+' || key === '=') [key, shift] = ['=', false];
  else if (key.length === 1) {
    // On a keyboard for another script the key's place says which letter.
    const letter = /^Key([A-Z])$/.exec(e.code);
    key = !/^[\x21-\x7e]$/.test(key) && letter ? letter[1] : key.toUpperCase();
  }
  return [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', shift && 'Shift', e.metaKey && 'Meta', key].filter(Boolean).join('+');
}

/** The keys of each shortcut: the person's own where they chose some. '' is none. */
export function keysOf(own: Record<string, string>): Record<Shortcut, string> {
  return Object.fromEntries(SHORTCUTS.map((s) => [s.id, own[s.id] ?? s.keys])) as Record<Shortcut, string>;
}

export function shortcutFor(e: KeyPress, own: Record<string, string>): Shortcut | null {
  const c = combo(e);
  if (!c) return null;
  const all = keysOf(own);
  return SHORTCUTS.find((s) => all[s.id] === c)?.id ?? null;
}

/** Why keys can't be a shortcut, or '' when they can. */
export function refuse(keys: string, id: Shortcut, own: Record<string, string>): string {
  const parts = keys.split('+');
  const key = parts.at(-1)!;
  const plain = !/^F\d+$/.test(key) && !parts.some((p) => p === 'Ctrl' || p === 'Alt' || p === 'Meta');
  if (plain) return 'Start with Ctrl, Alt or an F key.';
  if (/^Ctrl\+[A-Z[\]\\]$/.test(keys)) return `Shells use ${keys}. Add Shift.`;
  if (/^Ctrl\+Shift\+[TNWQ]$/.test(keys) || /^Ctrl\+(Shift\+)?Tab$/.test(keys)) return `Browsers keep ${keys} for themselves.`;
  const all = keysOf(own);
  const other = SHORTCUTS.find((s) => s.id !== id && all[s.id] === keys);
  return other ? `${other.name} has those keys.` : '';
}

/** What a key on the phone's key row sends after Ctrl or Alt was tapped. */
export function withModifiers(data: string, ctrl: boolean, alt: boolean): string {
  let out = data;
  if (ctrl && data.length === 1) {
    const c = data.toUpperCase().charCodeAt(0);
    if (c >= 0x40 && c <= 0x5f) out = String.fromCharCode(c & 0x1f);
    else if (data === ' ') out = '\0';
    else if (data === '?') out = '\x7f';
  }
  return alt ? '\x1b' + out : out;
}
