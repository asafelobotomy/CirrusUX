// The file manager's shapes and rules that need no page: paths, names,
// permissions in words, and what a transfer list adds up to.
import type { PersonFolder } from '../people/people';

export interface Entry {
  name: string; type: 'folder' | 'file' | 'link' | 'other'; size: number; modified: string;
  owner: string; group: string; mode: string; locked?: string;
  /** Bits beside the mode: u (runs as its owner), g (a folder gives its group to what is put in it), t (only its owner may delete something in the folder). */
  special?: string;
  /** What a folder holds, once counted (withSizes). */
  held?: Size;
}
export interface Listing {
  path: string; place: string; label: string; locked?: string; readOnly?: boolean;
  self: Entry; entries: Entry[];
  /** Everything there, shown or not. */
  total: number;
  /** The order the server put them in before it left any out. */
  sort?: Sort; down?: boolean;
}
export type Reach = 'read' | 'change';
export interface Drive {
  path: string; label: string; locked?: string; diskSize: number; diskFree: number;
  owner: string; group: string; mode: string; reach: Record<string, Reach> | null;
}
export interface Deleted { id: string; place: string; path: string; type: string; size: number; by: string; at: string; /** At least size. */ more?: boolean; /** Size is known; a folder deleted before 0.16.0 has none. */ counted?: boolean }
export interface Places { readOnly?: boolean; drives: Drive[]; deleted: Deleted[] }

/** What a folder holds; more: at least this. */
export interface Size { size: number; files: number; more?: boolean }
export interface Sizes { path: string; total: Size; folders: Record<string, Size> }

/** The entries with each folder's size filled in, where it is known. */
export const withSizes = (list: Entry[], s: Sizes | null): Entry[] =>
  s ? list.map((e) => { const h = e.type === 'folder' && Object.hasOwn(s.folders, e.name) ? s.folders[e.name] : null; return h ? { ...e, size: h.size, held: h } : e; }) : list;

/** What a selection adds up to; more: at least that, or not counted yet. */
export const sumOf = (list: Entry[]): Size => ({
  size: list.reduce((n, e) => n + e.size, 0), files: list.reduce((n, e) => n + (e.type === 'folder' ? (e.held?.files ?? 0) : 1), 0),
  more: list.some((e) => e.type === 'folder' && (!e.held || e.held.more)),
});

export const join = (dir: string, name: string): string => (dir === '/' ? '/' : dir + '/') + name;
export const baseOf = (p: string): string => p.slice(p.lastIndexOf('/') + 1) || '/';
export const dirOf = (p: string): string => p.slice(0, p.lastIndexOf('/')) || '/';
export const within = (p: string, dir: string): boolean => p === dir || p.startsWith(dir === '/' ? '/' : dir + '/');

/** A folder in the page's address, and back. */
export const toSub = (p: string): string => p.split('/').filter(Boolean).map(encodeURIComponent).join('/');
export function fromSub(sub: string): string {
  try {
    return sub ? '/' + sub.split('/').map(decodeURIComponent).join('/') : '';
  } catch {
    return '';
  }
}

/** The way from a drive down to a folder. */
export function trail(label: string, place: string, path: string): { label: string; path: string }[] {
  const out = [{ label, path: place }];
  let at = place;
  for (const part of path.slice(place.length).split('/').filter(Boolean)) out.push({ label: part, path: (at = join(at, part)) });
  return out;
}

/** What is wrong with a new name, or ''. */
export function nameProblem(name: string, taken: string[]): string {
  if (!name) return 'Enter a name.';
  if (name === '.' || name === '..' || name.includes('/')) return "A name can't hold a slash.";
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(name)) return 'That name has invisible characters.';
  if (new TextEncoder().encode(name).length > 255) return 'That name is too long.';
  if (name.startsWith('.')) return 'Names that start with a dot are hidden and locked.';
  if (taken.includes(name)) return 'That name is taken here.';
  return '';
}

/** A name like this one that isn't taken: "a (2).txt". */
export function freeName(name: string, taken: string[], folder = false): string {
  if (!taken.includes(name)) return name;
  const [, base, end] = (!folder && /^(.+?)((?:\.tar)?\.[^.]+)$/.exec(name)) || ['', name, ''];
  const plain = base.replace(/ \(\d+\)$/, '');
  for (let n = 2; ; n++) {
    // Room for the number in what may be 255 bytes long.
    let cut = plain;
    while (new TextEncoder().encode(`${cut} (${n})${end}`).length > 255) cut = cut.slice(0, -1);
    const x = `${cut} (${n})${end}`;
    if (!taken.includes(x)) return x;
  }
}

/** What a click on a row picks: it alone, one more or less (Ctrl), or all
 *  from the last one clicked (Shift). */
export function pickBy(names: string[], had: string[], name: string, last: string, how: { more: boolean; range: boolean }): string[] {
  const a = names.indexOf(last), b = names.indexOf(name);
  if (how.range && a >= 0) return [...new Set([...(how.more ? had : []), ...names.slice(Math.min(a, b), Math.max(a, b) + 1)])];
  if (how.more) return had.includes(name) ? had.filter((x) => x !== name) : [...had, name];
  return [name];
}

export type Kind = 'folder' | 'video' | 'audio' | 'picture' | 'text' | 'code' | 'archive' | 'file';
const KINDS: [Kind, string][] = [
  ['video', 'mkv mp4 avi mov webm m4v ts mpg'], ['audio', 'mp3 flac ogg opus m4a m4b wav aac'],
  ['picture', 'jpg jpeg png gif webp avif heic svg tif tiff'], ['text', 'txt md pdf srt sub nfo log epub doc docx odt csv'],
  ['code', 'json yml yaml toml conf ini env sh py js go html css xml'], ['archive', 'zip tar gz zst xz 7z rar age iso'],
];
export function kindOf(e: Pick<Entry, 'name' | 'type'>): Kind {
  if (e.type === 'folder') return 'folder';
  const ext = e.name.replace(/\.part$/, '').split('.').pop()!.toLowerCase();
  return KINDS.find(([, all]) => all.split(' ').includes(ext))?.[0] ?? 'file';
}

/** 644 as rw-r--r--. With special bits as ls shows them: 775 and g as rwxrwsr-x. */
export function rwx(mode: string, special = ''): string {
  const out = [...mode].flatMap((d) => ['r', 'w', 'x'].map((c, i) => (Number(d) & (4 >> i) ? c : '-')));
  for (const [bit, at, on] of [['u', 2, 's'], ['g', 5, 's'], ['t', 8, 't']] as const) {
    if (special.includes(bit)) out[at] = out[at] === 'x' ? on : on.toUpperCase();
  }
  return out.join('');
}
/** The digit chmod puts before the other three for special bits, or ''. */
export const specialDigit = (special = ''): string =>
  String((special.includes('u') ? 4 : 0) + (special.includes('g') ? 2 : 0) + (special.includes('t') ? 1 : 0)).replace('0', '');
/** What a special bit means, for whoever is about to change permissions. */
export function specialNote(special = '', folder: boolean): string {
  if (folder) {
    return [special.includes('g') ? 'New things in this folder get its group (set-group).' : '', special.includes('t') ? 'Only its owner can delete something in it (sticky).' : ''].filter(Boolean).join(' ') + (/[gt]/.test(special) ? ' That is kept.' : '');
  }
  return /[ug]/.test(special) ? 'This program runs as its owner or group (setuid). Changing its permissions here takes that away.' : '';
}

export const WHO = ['owner', 'group', 'others'] as const;
export const mayRead = (mode: string, who: number): boolean => !!(Number(mode[who]) & 4);
export const mayChange = (mode: string, who: number): boolean => !!(Number(mode[who]) & 2);

/** The permissions after ticking one box. A folder is opened by reading it,
 *  so its x goes with r; changing needs reading; a program stays one. */
export function withMode(mode: string, folder: boolean, who: number, what: Reach, on: boolean): string {
  let d = Number(mode[who]);
  if (what === 'read') d = on ? d | 4 | (folder ? 1 : 0) : 0;
  else d = on ? d | 6 | (folder ? 1 : 0) : d & ~2;
  return mode.slice(0, who) + d + mode.slice(who + 1);
}

/** Whether someone with chosen folders may change what is at a path. */
export const mayChangeAt = (level: string, folders: PersonFolder[], path: string): boolean =>
  level === 'all' || (level === 'own' && folders.some((f) => f.change && within(path, f.path)));

const TYPES: Record<string, string> = { video: 'video', audio: 'audio', picture: 'picture', archive: 'archive', text: 'document', code: 'code' };
/** What something is, in words: "Folder", "MKV video", "File". */
export function typeOf(e: Pick<Entry, 'name' | 'type'>): string {
  if (e.type !== 'file') return { folder: 'Folder', link: 'Link', other: 'Special file' }[e.type];
  const ext = e.name.lastIndexOf('.') > 0 ? e.name.slice(e.name.lastIndexOf('.') + 1).toUpperCase() : '';
  const kind = TYPES[kindOf(e)] ?? 'file';
  return ext && ext.length <= 6 ? `${ext} ${kind}` : kind[0].toUpperCase() + kind.slice(1);
}

/** Whether a line of Activity is about this path, and not one that starts the same. */
export function names(what: string, path: string): boolean {
  for (let i = what.indexOf(path); i >= 0; i = what.indexOf(path, i + 1)) if ([undefined, ' ', ',', ':'].includes(what[i + path.length])) return true;
  return false;
}

export type Sort = 'name' | 'size' | 'modified';
export function sorted(list: Entry[], by: Sort, down: boolean): Entry[] {
  const dir = down ? -1 : 1;
  const cmp = (a: Entry, b: Entry) => (by === 'size' ? a.size - b.size : by === 'modified' ? Date.parse(a.modified) - Date.parse(b.modified) : 0) || a.name.localeCompare(b.name, 'en', { numeric: true, sensitivity: 'base' });
  return [...list].sort((a, b) => Number(b.type === 'folder') - Number(a.type === 'folder') || dir * cmp(a, b));
}
