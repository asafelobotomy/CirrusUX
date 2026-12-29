// Copy, cut, paste, Copy to, Move to, renaming and uploads. These happen at
// once, since each can be undone from the message that says so or from
// Activity, and nothing is ever overwritten.
import { offline } from '../state/send';
import { toast } from '../state/ui.svelte';
import { loadChangelog } from '../sync.svelte';
import * as api from './api';
import { baseOf, dirOf, freeName, join, within, type Entry } from './files';
import { fm, reload, type Sending } from './manager.svelte';

export interface Thing { path: string; folder: boolean }
/** What to do with names that are taken where things go. */
export type Clash = 'both' | 'skip' | '';

export const moves = $state({
  /** What was copied or cut, until something else is. */
  clip: null as { things: Thing[]; cut: boolean } | null,
  /** A question about taken names, waiting for its answer. */
  clash: null as { names: string[]; to: string; answer: (c: Clash) => void } | null,
  /** The name being changed in the open folder, or ''. */
  renaming: '',
});

export const thingsOf = (list: Entry[]): Thing[] => list.map((e) => ({ path: join(fm.list!.path, e.name), folder: e.type === 'folder' }));
const count = (n: number, one: string): string => (n === 1 ? one : `${n} things`);

export function take(list: Entry[], cut: boolean): void {
  if (!list.length) return;
  moves.clip = { things: thingsOf(list), cut };
  toast(`${count(list.length, list[0].name)} ${cut ? 'cut' : 'copied'}. Open a folder and paste.`, 'info');
}

export async function paste(): Promise<void> {
  const c = moves.clip;
  if (!c || !fm.list) return;
  if (await send(c.things, fm.list.path, c.cut) && c.cut && moves.clip === c) moves.clip = null;
}

const askClash = (names: string[], to: string): Promise<Clash> =>
  new Promise((ok) => (moves.clash = { names, to, answer: (c) => { moves.clash = null; ok(c); } }));

/** Copies or moves things into a folder. True once it has started. */
export async function send(things: Thing[], to: string, move: boolean): Promise<boolean> {
  if (offline('files_copy')) return false;
  if (things.some((t) => t.folder && within(to, t.path))) {
    toast("A folder can't be put inside itself.", 'warn');
    return false;
  }
  if (move) things = things.filter((t) => dirOf(t.path) !== to);
  if (!things.length) {
    toast('It is in this folder already.', 'info');
    return false;
  }
  let taken: string[];
  try {
    taken = (fm.list?.path === to && !fm.match ? fm.list : await api.listFolder(to)).entries.map((e) => e.name);
  } catch (e) {
    toast((e as Error).message, 'warn');
    return false;
  }
  // A copy beside the original is meant to have another name. Elsewhere it
  // may be the same thing again, so that is a question.
  const clash = things.filter((t) => dirOf(t.path) !== to && taken.includes(baseOf(t.path)));
  if (clash.length) {
    const c = await askClash(clash.map((t) => baseOf(t.path)), to);
    if (!c) return false;
    if (c === 'skip') things = things.filter((t) => !clash.includes(t));
  }
  const jobs = things.map((t) => {
    const name = freeName(baseOf(t.path), taken, t.folder);
    taken.push(name);
    return { from: t.path, to: join(to, name) };
  });
  if (jobs.length) void run(jobs, to, move);
  return true;
}

/** Sends files into the open folder, one after another. Names that are
 *  taken there are asked about first, as for a paste. */
export async function upload(files: File[]): Promise<void> {
  if (!files.length || !fm.list || offline('files_put')) return;
  const dir = fm.list.path;
  // What the page shows is enough to ask; the server refuses a taken name anyway.
  const taken = fm.match ? await api.listFolder(dir).then((l) => l.entries.map((e) => e.name), () => []) : fm.list.entries.map((e) => e.name);
  let jobs = files.map((file) => ({ file, name: file.name }));
  const clash = jobs.filter((j) => taken.includes(j.name));
  if (clash.length) {
    const c = await askClash(clash.map((j) => j.name), dir);
    if (!c) return;
    if (c === 'skip') jobs = jobs.filter((j) => !clash.includes(j));
    const used = [...taken, ...jobs.map((j) => j.name)];
    for (const j of c === 'both' ? clash : []) used.push((j.name = freeName(j.name, used)));
  }
  const from = fm.sending.length;
  fm.sending.push(...jobs.map((j): Sending => ({ name: j.name, to: join(dir, j.name), size: j.file.size, sent: 0, state: 'waiting', what: 'upload', stop: new AbortController() })));
  for (const [i, j] of jobs.entries()) {
    const s = fm.sending[from + i];
    if (s.stop.signal.aborted) { s.state = 'failed'; s.error = 'Stopped'; continue; }
    s.state = 'going';
    try {
      await api.upload(s.to, j.file, (n) => (s.sent = n), s.stop.signal);
      s.state = 'done';
    } catch (e) {
      s.state = 'failed';
      s.error = (e as Error).message;
    }
  }
  void loadChangelog();
  if (fm.list?.path === dir) await reload();
}

async function arrived(path: string): Promise<boolean> {
  await new Promise((r) => setTimeout(r, 800));
  return api.listFolder(dirOf(path)).then((l) => l.entries.some((e) => e.name === baseOf(path)), () => false);
}

async function run(jobs: { from: string; to: string }[], to: string, move: boolean): Promise<void> {
  const rows = jobs.map((j) => {
    const s = $state<Sending>({ name: baseOf(j.from), to: j.to, size: 0, sent: 0, state: 'waiting', what: move ? 'move' : 'copy', stop: new AbortController() });
    return s;
  });
  // Most are over before a list of them would be worth looking at.
  const show = setTimeout(() => fm.sending.push(...rows), 700);
  const undo: { action: string; args: Record<string, string> }[] = [];
  let done = 0, left = 0, skipped = 0, wrong = '';
  for (const [i, j] of jobs.entries()) {
    const s = rows[i];
    if (s.stop.signal.aborted) { s.state = 'failed'; s.error = 'Stopped'; continue; }
    s.state = 'going';
    try {
      const p = await api.copy(j.from, j.to, move, (x) => { s.sent = x.done; s.size = x.size; }, s.stop.signal);
      s.state = 'done';
      done++;
      left += p.left ?? 0;
      skipped += p.skipped ?? 0;
      if (!move) undo.push({ action: 'files_delete', args: { file: j.to } });
      else if (p.renamed) undo.push({ action: 'files_move', args: { file: j.to, to: j.from } });
    } catch (e) {
      // Stopped a moment too late, it is there after all.
      if (s.stop.signal.aborted && await arrived(j.to)) { s.state = 'done'; done++; continue; }
      s.state = 'failed';
      s.error = s.stop.signal.aborted ? 'Stopped' : (e as Error).message;
      wrong ||= s.error;
    }
  }
  clearTimeout(show);
  void loadChangelog();
  await reload();
  if (fm.list?.path === to) fm.picked = jobs.map((j) => baseOf(j.to)).filter((n) => fm.list!.entries.some((e) => e.name === n));
  const what = `${move ? 'Moved' : 'Copied'} ${done} of ${jobs.length}`;
  if (wrong) toast(jobs.length > 1 ? `${what}. ${wrong}` : wrong, 'warn', back(undo));
  else if (left) toast('Moved. Some files changed meanwhile, so they are still in the old place too.', 'warn');
  else toast(`${move ? 'Moved' : 'Copied'} ${count(jobs.length, baseOf(jobs[0].to))} to ${baseOf(to)}${skipped ? `. ${skipped === 1 ? '1 special file was' : `${skipped} special files were`} left out` : ''}`, 'ok', back(undo));
}

function back(list: { action: string; args: Record<string, string> }[]): { label: string; run: () => void } | undefined {
  if (!list.length) return undefined;
  return {
    label: 'Undo',
    run: () => void (async () => {
      try {
        for (const q of [...list].reverse()) await api.change(q);
        toast('Undone', 'ok');
      } catch (e) {
        toast((e as Error).message, 'warn');
      }
      void loadChangelog();
      await reload();
    })(),
  };
}

/** Gives something a new name in its folder, at once. */
export async function rename(file: string, to: string): Promise<void> {
  moves.renaming = '';
  if (baseOf(file) === to || offline('files_move')) return;
  const dir = dirOf(file);
  const args = { file, to: join(dir, to) };
  fm.busy = true;
  try {
    await api.change({ action: 'files_move', args });
    toast(`Renamed to ${to}`, 'ok', back([{ action: 'files_move', args: { file: args.to, to: args.file } }]));
  } catch (e) {
    toast((e as Error).message, 'warn');
  } finally {
    fm.busy = false;
    void loadChangelog();
    await reload();
    if (fm.list?.path === dir && fm.list.entries.some((e) => e.name === to)) fm.picked = [to];
  }
}
