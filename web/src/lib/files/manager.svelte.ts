// What the file manager shows and does: the folder that is open, what is
// ticked, and the changes that are confirmed first. Copying, moving and
// renaming are in moves.svelte.ts.
import { mode, can } from '../api.svelte';
import { fmtBytes } from '../format';
import { d3, offline } from '../state/send';
import { ask, go, toast } from '../state/ui.svelte';
import { loadChangelog } from '../sync.svelte';
import * as api from './api';
import { baseOf, dirOf, freeName, join, mayChangeAt, rwx, specialDigit, toSub, type Deleted, type Entry, type Listing, type Places, type Sizes, type Sort } from './files';

export interface Sending { name: string; to: string; size: number; sent: number; state: 'waiting' | 'going' | 'done' | 'failed'; what: 'upload' | 'copy' | 'move'; error?: string; stop: AbortController }

export const fm = $state({
  places: null as Places | null,
  list: null as Listing | null,
  error: '',
  loading: false,
  /** How much the folders in the open one hold, and whether that is being counted. */
  sizes: null as Sizes | null,
  counting: false,
  /** Names ticked in the open folder. */
  picked: [] as string[],
  match: '',
  /** The order of the list. A folder too big to show whole is sorted by the server. */
  by: 'name' as Sort,
  down: false,
  sending: [] as Sending[],
  busy: false,
});

let asked = 0;
let count = new AbortController();

/** Counts the folders here. The list is there already, so this may take its
 *  time, and a failure only leaves the sizes out. */
async function countSizes(l: Listing): Promise<void> {
  count.abort();
  const mine = (count = new AbortController());
  if (fm.sizes?.path !== l.path) fm.sizes = null;
  fm.counting = l.entries.some((e) => e.type === 'folder') || l.total > l.entries.length;
  if (!fm.counting) return;
  try {
    const s = await api.folderSizes(l.path, mine.signal);
    if (!mine.signal.aborted) fm.sizes = s;
  } catch {
    if (!mine.signal.aborted) fm.sizes = null;
  } finally {
    if (!mine.signal.aborted) fm.counting = false;
  }
}
/** Stops counting, when the page is left. */
export const stopCounting = (): void => { count.abort(); fm.counting = false; fm.sizes = null; };


export async function loadPlaces(): Promise<void> {
  try {
    fm.places = await api.places();
  } catch (e) {
    fm.error = (e as Error).message;
  }
}

/** Opens a folder. Only the last one asked for counts. */
export async function openFolder(path: string, match = '', again = false): Promise<void> {
  const n = ++asked;
  fm.loading = true;
  try {
    const l = await api.listFolder(path, match, fm.by, fm.down);
    if (n !== asked) return;
    // A search in the same folder changes no sizes.
    if (again || !match || fm.list?.path !== path) void countSizes(l);
    if (fm.list?.path !== path) fm.picked = [];
    fm.list = l;
    fm.picked = fm.picked.filter((x) => l.entries.some((e) => e.name === x));
    fm.error = '';
  } catch (e) {
    if (n !== asked) return;
    fm.list = null;
    fm.error = (e as Error).message;
  } finally {
    if (n === asked) fm.loading = false;
  }
}
export const reload = async (): Promise<void> => {
  await Promise.all([fm.list ? openFolder(fm.list.path, fm.match, true) : null, loadPlaces()]);
};

/** How many things in the open folder aren't shown, because it holds more than fit. */
export const hidden = (): number => (fm.list ? Math.max(0, fm.list.total - fm.list.entries.length) : 0);

/** Sorts by a column; again turns it round. What isn't shown has to be asked for in that order. */
export function sortBy(s: Sort): void {
  if (fm.by === s) fm.down = !fm.down;
  else { fm.by = s; fm.down = s !== 'name'; }
  if (hidden() && fm.list) void openFolder(fm.list.path, fm.match);
}

export const picked = (): Entry[] => fm.list?.entries.filter((e) => fm.picked.includes(e.name)) ?? [];

/** Why nothing in the open folder can be changed, or ''. */
export function fixed(): string {
  const l = fm.list;
  if (!l) return ' ';
  if (l.locked) return l.locked;
  if (l.readOnly || fm.places?.readOnly) return `The file manager is view only on ${mode.server} (FILES=read).`;
  if (!mayChangeAt(mode.may.files, mode.folders, l.path)) return can('files', 'own') ? 'You can view this folder, not change it.' : 'Your account can view files, not change them.';
  return '';
}

type Change = { action: string; args: Record<string, string> };
type Act = { label: string; run: () => void };

/** Runs changes one after another; the first that fails stops them. undo is
 *  asked once the page shows the result, for a button on the message. */
async function run(list: Change[], said: string, undo?: () => Act | undefined): Promise<void> {
  fm.busy = true;
  let done = 0, wrong = '';
  try {
    for (const q of list) {
      await api.change(q);
      done++;
    }
  } catch (e) {
    wrong = (done ? `${done} of ${list.length} done, then: ` : '') + (e as Error).message;
  }
  fm.busy = false;
  fm.picked = [];
  void loadChangelog();
  await reload();
  if (wrong) toast(wrong, 'warn');
  else if (mode.live) toast(`${said}. Saved in Activity.`, 'ok', undo?.()); // the sample data says so itself
}

const things = (list: Entry[]): string => (list.length === 1 ? list[0].name : `${list.length} things`);
const here = (name: string): string => join(fm.list!.path, name);

export function makeFolder(name: string): void {
  const file = here(name);
  if (!offline('files_folder')) void run([{ action: 'files_folder', args: { file } }], `Created ${name}`);
}

export function remove(list: Entry[]): void {
  if (offline('files_delete')) return;
  ask({
    title: `Delete ${things(list)}?`, body: `${list.length === 1 ? 'It goes' : 'They go'} to Deleted files on the same disk. Space is freed only when you empty that.${d3()}`,
    will: list.length > 1 ? list.slice(0, 6).map((e) => e.name).concat(list.length > 6 ? [`and ${list.length - 6} more`] : []) : undefined,
    command: list.length === 1 ? here(list[0].name) : `${list.length} things in ${fm.list!.path}`, undo: 'Restore', undoNote: 'Restore it from Deleted files or Activity.',
    confirmLabel: 'Delete', danger: true, changelog: `Deleted ${things(list)}`,
    run: () => {
      const paths = list.map((e) => here(e.name));
      void run(paths.map((file) => ({ action: 'files_delete', args: { file } })), `Deleted ${things(list)}`, () => putBack(paths));
    },
  });
}

/** Undo for a delete: puts back the newest deleted thing of each path. */
function putBack(paths: string[]): Act | undefined {
  const found = paths.map((p) => (fm.places?.deleted ?? []).filter((d) => d.path === p).sort((a, b) => Date.parse(b.at) - Date.parse(a.at))[0]);
  if (found.some((d) => !d)) return undefined;
  return { label: 'Undo', run: () => void run(found.map((d) => ({ action: 'files_restore', args: { trash: d.id, file: d.path } })), `Restored ${found.length === 1 ? baseOf(found[0].path) : `${found.length} things`}`) };
}

export function permit(list: Entry[], modeTo: string, words: string[]): void {
  if (offline('files_permit')) return;
  const self = list.length === 1 && list[0] === fm.list!.self;
  const folder = list[0].type === 'folder'; // a folder keeps its shared group and sticky bit
  ask({
    title: `Change who can use ${things(list)}?`, body: `Only ${list.length === 1 ? 'this one changes' : 'these change'}, not what's inside a folder.${d3()}`, will: words,
    command: `chmod ${specialDigit(folder ? list[0].special?.replace('u', '') : '')}${modeTo} (${rwx(list[0].mode, list[0].special)} becomes ${rwx(modeTo, folder ? list[0].special?.replace('u', '') : '')})`, undo: 'Reset', undoNote: 'Undo it in Activity.', confirmLabel: 'Change permissions', changelog: `Changed the permissions of ${things(list)}`,
    run: () => void run(list.map((e) => ({ action: 'files_permit', args: { file: self ? fm.list!.path : here(e.name), was: e.mode, mode: modeTo } })), 'Permissions changed'),
  });
}

/** Puts a deleted thing back. If its name was taken meanwhile, it can come
 *  back beside the new one under a name with a number. */
export async function restore(d: Deleted): Promise<void> {
  if (offline('files_restore')) return;
  const name = baseOf(d.path), dir = dirOf(d.path);
  const back = (to?: string) => {
    void run([{ action: 'files_restore', args: { trash: d.id, file: d.path, ...(to ? { to } : {}) } }], `Restored ${baseOf(to ?? d.path)}`);
    if (!mode.live) toast(`${baseOf(to ?? d.path)} is back in ${dir}`, 'ok');
  };
  // Names like it are enough to find a free one. If the folder can't be read, the server says why.
  const taken = await api.listFolder(dir, name.split('.')[0] || name).then((l) => l.entries.map((e) => e.name), () => [] as string[]);
  if (!taken.includes(name)) return back();
  const free = freeName(name, taken, d.type === 'folder');
  ask({
    title: `${name} is there already`, body: `Something new has that name in ${dir}. Keep both puts the deleted one back as ${free}. Nothing is overwritten.${d3()}`,
    command: `${d.path} → ${free}`, undoNote: 'Delete it again to undo.', confirmLabel: 'Keep both', changelog: `Restored ${name} as ${free}`, run: () => back(join(dir, free)),
  });
}
const freed = (list: Deleted[]): string => {
  const size = list.reduce((n, d) => n + d.size, 0);
  const over = list.some((d) => d.more || (d.type === 'folder' && !d.counted));
  return size || !over ? `Frees ${over ? 'over ' : ''}${fmtBytes(size, false, true)}.` : 'Frees the space it takes.';
};
export function purge(d: Deleted): void {
  if (offline('files_purge')) return;
  const name = baseOf(d.path);
  ask({
    title: `Delete ${name} for good?`, body: `${freed([d])}${d3()}`, command: d.path, confirmLabel: 'Delete for good', danger: true, typed: name,
    changelog: `Deleted ${name} for good`, run: () => void run([{ action: 'files_purge', args: { trash: d.id, file: d.path, confirm: name } }], `Deleted ${name} for good`),
  });
}
/** Empties Deleted files: everything listed, for good. */
export function purgeAll(list: Deleted[]): void {
  if (!list.length || offline('files_purge')) return;
  if (list.length === 1) return purge(list[0]);
  ask({
    title: `Delete all ${list.length} for good?`, body: `${freed(list)}${d3()}`, will: list.slice(0, 6).map((d) => baseOf(d.path)).concat(list.length > 6 ? [`and ${list.length - 6} more`] : []),
    command: `${list.length} things in Deleted files`, confirmLabel: 'Delete for good', danger: true, typed: 'empty',
    changelog: 'Emptied Deleted files', run: () => void run(list.map((d) => ({ action: 'files_purge', args: { trash: d.id, file: d.path, confirm: baseOf(d.path) } })), 'Emptied Deleted files'),
  });
}

export function download(e: Entry): void {
  if (!mode.live) return toast("Sample files can't be downloaded", 'info');
  const a = document.createElement('a');
  a.href = api.downloadURL(here(e.name));
  a.download = e.name;
  a.click();
}

export const show = (path: string): void => go('file-manager', toSub(path));
