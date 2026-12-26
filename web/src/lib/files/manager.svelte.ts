// What the file manager shows and does: the folder that is open, what is
// ticked, and the changes, each confirmed first.
import { mode, can } from '../api.svelte';
import { fmtBytes } from '../format';
import { d3, offline } from '../state/send';
import { ask, go, toast } from '../state/ui.svelte';
import { loadChangelog } from '../sync.svelte';
import * as api from './api';
import { baseOf, dirOf, join, mayChangeAt, rwx, toSub, type Deleted, type Entry, type Listing, type Places } from './files';

export interface Sending { name: string; to: string; size: number; sent: number; state: 'waiting' | 'going' | 'done' | 'failed'; error?: string; stop: AbortController }

export const fm = $state({
  places: null as Places | null,
  list: null as Listing | null,
  error: '',
  loading: false,
  /** Names ticked in the open folder. */
  picked: [] as string[],
  match: '',
  sending: [] as Sending[],
  busy: false,
});

let asked = 0;

export async function loadPlaces(): Promise<void> {
  try {
    fm.places = await api.places();
  } catch (e) {
    fm.error = (e as Error).message;
  }
}

/** Opens a folder. Only the last one asked for counts. */
export async function openFolder(path: string, match = ''): Promise<void> {
  const n = ++asked;
  fm.loading = true;
  try {
    const l = await api.listFolder(path, match);
    if (n !== asked) return;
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
  await Promise.all([fm.list ? openFolder(fm.list.path, fm.match) : null, loadPlaces()]);
};

export const picked = (): Entry[] => fm.list?.entries.filter((e) => fm.picked.includes(e.name)) ?? [];

/** Why nothing in the open folder can be changed, or ''. */
export function fixed(): string {
  const l = fm.list;
  if (!l) return ' ';
  if (l.locked) return l.locked;
  if (l.readOnly || fm.places?.readOnly) return `The file manager can only look on ${mode.server} (FILES=read).`;
  if (!mayChangeAt(mode.may.files, mode.folders, l.path)) return can('files', 'own') ? 'You may look here, not change anything.' : 'Your account may look at files, not change them.';
  return '';
}

/** Runs changes one after another; the first that fails stops them. */
async function run(list: { action: string; args: Record<string, string> }[], said: string): Promise<void> {
  fm.busy = true;
  let done = 0;
  try {
    for (const q of list) {
      await api.change(q);
      done++;
    }
    if (mode.live) toast(`${said}. Written down in Activity.`, 'ok'); // the sample data says so itself
  } catch (e) {
    toast((done ? `${done} of ${list.length} done, then: ` : '') + (e as Error).message, 'warn');
  } finally {
    fm.busy = false;
    fm.picked = [];
    void loadChangelog();
    await reload();
  }
}

const things = (list: Entry[]): string => (list.length === 1 ? list[0].name : `${list.length} things`);
const here = (name: string): string => join(fm.list!.path, name);

export function makeFolder(name: string): void {
  const file = here(name);
  if (!offline('files_folder')) void run([{ action: 'files_folder', args: { file } }], `Made the folder ${name}`);
}

export function move(list: Entry[], to: string): void {
  if (offline('files_move')) return;
  ask({
    title: `Move ${things(list)}?`, body: `To ${to}. Nothing there is written over: if a name is taken, it stays where it is.${d3()}`,
    will: list.length > 1 ? list.slice(0, 6).map((e) => e.name).concat(list.length > 6 ? [`and ${list.length - 6} more`] : []) : undefined,
    command: `${fm.list!.path} → ${to}`, undo: 'Move it back', undoNote: 'Undo it from Activity, or move it back here.', confirmLabel: 'Move', changelog: `Moved ${things(list)} to ${to}`,
    run: () => void run(list.map((e) => ({ action: 'files_move', args: { file: here(e.name), to: join(to, e.name) } })), `Moved ${things(list)}`),
  });
}

export function rename(e: Entry, name: string): void {
  if (offline('files_move')) return;
  ask({
    title: `Rename ${e.name}?`, body: `To ${name}. An app that knows it by the old name has to look for it again.${d3()}`, command: `${here(e.name)} → ${name}`,
    undo: 'Rename it back', undoNote: 'Undo it from Activity.', confirmLabel: 'Rename', changelog: `Renamed ${e.name} to ${name}`,
    run: () => void run([{ action: 'files_move', args: { file: here(e.name), to: here(name) } }], `Renamed to ${name}`),
  });
}

export function remove(list: Entry[]): void {
  if (offline('files_delete')) return;
  ask({
    title: `Delete ${things(list)}?`, body: `${list.length === 1 ? 'It goes' : 'They go'} to the deleted files on the same disk, and can be put back from there. The space comes free only when you empty them.${d3()}`,
    will: list.length > 1 ? list.slice(0, 6).map((e) => e.name).concat(list.length > 6 ? [`and ${list.length - 6} more`] : []) : undefined,
    command: list.length === 1 ? here(list[0].name) : `${list.length} things in ${fm.list!.path}`, undo: 'Put back', undoNote: 'Put it back from Deleted files, or from Activity.',
    confirmLabel: 'Delete', danger: true, changelog: `Deleted ${things(list)}`,
    run: () => void run(list.map((e) => ({ action: 'files_delete', args: { file: here(e.name) } })), `Deleted ${things(list)}`),
  });
}

export function permit(list: Entry[], modeTo: string, words: string[]): void {
  if (offline('files_permit')) return;
  const self = list.length === 1 && list[0] === fm.list!.self;
  ask({
    title: `Change who can use ${things(list)}?`, body: `Only ${list.length === 1 ? 'this one changes' : 'these change'}, not what is inside a folder.${d3()}`, will: words,
    command: `chmod ${modeTo} (now ${rwx(modeTo)})`, undo: 'Set them back', undoNote: 'Undo it from Activity.', confirmLabel: 'Change permissions', changelog: `Changed the permissions of ${things(list)}`,
    run: () => void run(list.map((e) => ({ action: 'files_permit', args: { file: self ? fm.list!.path : here(e.name), was: e.mode, mode: modeTo } })), 'Permissions changed'),
  });
}

export function restore(d: Deleted): void {
  if (offline('files_restore')) return;
  void run([{ action: 'files_restore', args: { trash: d.id, file: d.path } }], `Put ${baseOf(d.path)} back`);
  if (!mode.live) toast(`${baseOf(d.path)} is back in ${dirOf(d.path)}`, 'ok');
}
export function purge(d: Deleted): void {
  if (offline('files_purge')) return;
  const name = baseOf(d.path);
  ask({
    title: `Delete ${name} for good?`, body: `It frees ${fmtBytes(d.size, false, true)} and can't be undone.${d3()}`, command: d.path, confirmLabel: 'Delete for good', danger: true, typed: name,
    changelog: `Deleted ${name} for good`, run: () => void run([{ action: 'files_purge', args: { trash: d.id, file: d.path, confirm: name } }], `Deleted ${name} for good`),
  });
}

export function download(e: Entry): void {
  if (!mode.live) return toast('The sample files are only names, so there is nothing to download', 'info');
  const a = document.createElement('a');
  a.href = api.downloadURL(here(e.name));
  a.download = e.name;
  a.click();
}

/** Sends files into the open folder, one after another. */
export async function send(files: File[]): Promise<void> {
  if (!files.length || offline('files_put')) return;
  const dir = fm.list!.path;
  const from = fm.sending.length;
  fm.sending.push(...files.map((f): Sending => ({ name: f.name, to: join(dir, f.name), size: f.size, sent: 0, state: 'waiting', stop: new AbortController() })));
  for (const [i, f] of files.entries()) {
    const s = fm.sending[from + i];
    if (s.stop.signal.aborted) { s.state = 'failed'; s.error = 'Stopped'; continue; }
    s.state = 'going';
    try {
      await api.upload(s.to, f, (n) => (s.sent = n), s.stop.signal);
      s.state = 'done';
    } catch (e) {
      s.state = 'failed';
      s.error = (e as Error).message;
    }
  }
  void loadChangelog();
  if (fm.list?.path === dir) await reload();
}

export const show = (path: string): void => go('file-manager', toSub(path));
