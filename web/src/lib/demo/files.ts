// A small made-up disk for demo mode. Changes last until a reload.
import { ApiError } from '../api.svelte';
import { at } from '../time.svelte';
import type { ActionReq } from '../state/send';
import { baseOf, dirOf, join, within, type Entry, type Listing, type Places, type Size, type Sizes } from '../files/files';
import type { Transfer } from '../files/transfers';

const f = (name: string, size: number, day: string, o: Partial<Entry> = {}): Entry => ({ name, type: 'file', size, modified: at('14:20', day).toISOString(), owner: 'alice', group: 'media', mode: '644', ...o });
const d = (name: string, day: string, o: Partial<Entry> = {}): Entry => f(name, 0, day, { type: 'folder', mode: '755', ...o });
const APP = "It belongs to an app. Change it from the app's own page.";
const S1 = '/srv/media/TV Shows/Blue Planet/Season 1';

const tree: Record<string, Entry[]> = {
  '/srv/media': [d('TV Shows', '2026-10-12'), d('Movies', '2026-10-28'), d('Music', '2026-10-31'), d('Books', '2026-08-02'), d('Scans', '2026-11-01', { owner: 'media', mode: '775' })],
  '/srv/media/TV Shows': [d('Blue Planet', '2026-09-12')],
  '/srv/media/TV Shows/Blue Planet': [d('Season 1', '2026-10-31')],
  [S1]: [
    d('Extras', '2026-09-12'), f('Blue Planet S01E01.mkv', 2.7e9, '2026-09-12'), f('Blue Planet S01E02.mkv', 2.6e9, '2026-09-12'),
    f('Blue Planet S01E03.mkv', 2.6e9, '2026-10-31', { mode: '600' }), f('Blue Planet S01E01.en.srt', 48e3, '2026-09-12'),
    f('Blue Planet S01E02.en.srt', 51e3, '2026-09-12'), f('tvshow.nfo', 2e3, '2026-09-14', { owner: 'jellyfin' }),
  ],
  '/srv/media/Movies': [f('Night Train.mkv', 4.1e9, '2026-10-28'), f('Night Train.jpg', 310e3, '2026-10-28')],
  '/srv/media/Music': [f('album-art.zip', 112e6, '2026-10-31')],
  '/srv/media/Books': [f('Garden notes.epub', 3.4e6, '2026-08-02')],
  '/srv/media/Scans': [f('scan_0411.pdf', 2.1e6, '2026-11-01', { owner: 'media' }), f('scan_0412.pdf', 1.8e6, '2026-11-01', { owner: 'media' })],
  '/srv/cirrusux/apps': ['audiobookshelf', 'jellyfin', 'navidrome'].map((n) => d(n, '2026-10-25', { owner: 'root', group: 'root', locked: APP })),
  '/home/alice': [d('Projects', '2026-10-30', { group: 'alice' }), f('recipes-backup.zip', 38e6, '2026-11-01', { group: 'alice', mode: '600' })],
};
const drives: Places['drives'] = [
  { path: '/srv/media', label: 'Media', diskSize: 1.9e12, diskFree: 554e9, owner: 'alice', group: 'media', mode: '775', reach: { alice: 'change', media: 'change' } },
  { path: '/home/alice', label: "alice's home", diskSize: 240e9, diskFree: 181e9, owner: 'alice', group: 'alice', mode: '750', reach: { alice: 'change' } },
  { path: '/srv/cirrusux/apps', label: 'Apps', locked: APP, diskSize: 240e9, diskFree: 181e9, owner: 'root', group: 'root', mode: '755', reach: { alice: 'read' } },
];
let deleted: Places['deleted'] = [{ id: '20261030-101500-0a1b2c3d', place: '/srv/media', path: '/srv/media/Movies/Old trailer.mp4', type: 'file', size: 84e6, by: 'alice', at: at('10:15', '2026-10-30').toISOString() }];
const kept = new Map<string, Entry>([[deleted[0].id, f('Old trailer.mp4', 84e6, '2026-06-01')]]);

const heldBy = (p: string): number => (tree[p] ?? []).reduce((n, e) => n + (e.type === 'folder' ? heldBy(join(p, e.name)) : e.size), 0) || (get(p)?.size ?? 0);
const wait = <T>(v: T): Promise<T> => new Promise((r) => setTimeout(() => r(structuredClone(v)), 120));
const get = (p: string): Entry | undefined => tree[dirOf(p)]?.find((e) => e.name === baseOf(p));
const take = (p: string): Entry => {
  const e = get(p);
  if (!e) throw new ApiError(409, `${baseOf(p)} isn't there any more`);
  tree[dirOf(p)] = tree[dirOf(p)].filter((x) => x !== e);
  return e;
};
function put(p: string, e: Entry): void {
  if (get(p)) throw new ApiError(409, `${baseOf(p)} is there already`);
  (tree[dirOf(p)] ??= []).push({ ...e, name: baseOf(p) });
}
function moveTree(from: string, to: string): void {
  for (const k of Object.keys(tree)) if (within(k, from)) { tree[to + k.slice(from.length)] = tree[k]; delete tree[k]; }
}

export const places = (): Promise<Places> => wait({ drives, deleted });
export function list(path: string, match: string): Promise<Listing> {
  const dr = drives.find((x) => within(path, x.path));
  if (!dr) return Promise.reject(new ApiError(409, `${path} isn't in a drive you can open here`));
  const all = (tree[path] ?? []).filter((e) => e.name.toLowerCase().includes(match.toLowerCase()));
  const self = get(path) ?? d(baseOf(path), '2026-10-31', { owner: dr.owner, group: dr.group, mode: dr.mode });
  return wait({ path, place: dr.path, label: dr.label, locked: dr.locked, self, entries: all, total: all.length });
}
export function sizes(path: string): Promise<Sizes> {
  const of = (p: string): Size => (tree[p] ?? []).reduce((n, e) => {
    const x = e.type === 'folder' ? of(join(p, e.name)) : { size: e.size, files: 1 };
    return { size: n.size + x.size, files: n.files + x.files };
  }, { size: 0, files: 0 });
  return wait({ path, total: of(path), folders: Object.fromEntries((tree[path] ?? []).filter((e) => e.type === 'folder').map((e) => [e.name, of(join(path, e.name))])) });
}
export async function change({ action, args = {} }: ActionReq): Promise<void> {
  await wait(0);
  const { file, to } = args;
  if (action === 'files_folder') put(file, d(baseOf(file), '2026-11-01'));
  if (action === 'files_move') { const e = take(file); put(to, e); moveTree(file, to); }
  if (action === 'files_permit') get(file)!.mode = args.mode;
  if (action === 'files_delete') {
    const held = heldBy(file);
    const e = take(file);
    const id = `demo-${deleted.length + 1}`;
    kept.set(id, e);
    deleted = [{ id, place: drives.find((x) => within(file, x.path))!.path, path: file, type: e.type, size: held, counted: true, by: 'alice', at: new Date(at('20:41')).toISOString() }, ...deleted];
  }
  if (action === 'files_restore') put(file, kept.get(args.trash)!);
  if (action === 'files_restore' || action === 'files_purge') deleted = deleted.filter((x) => x.id !== args.trash);
}
export async function copy(from: string, to: string, move: boolean): Promise<{ done: number; size: number; ended: boolean; renamed: boolean }> {
  await wait(0);
  if (get(to)) throw new ApiError(409, `There is already something called ${baseOf(to)}. Nothing was changed`);
  if (within(to, from)) throw new ApiError(409, "Something can't be put inside itself");
  if (move) { put(to, take(from)); moveTree(from, to); }
  else {
    put(to, structuredClone(get(from)!));
    for (const k of Object.keys(tree)) if (within(k, from)) tree[to + k.slice(from.length)] = structuredClone(tree[k]);
  }
  return { done: 0, size: 0, ended: true, renamed: move };
}
export async function upload(path: string, file: File, progress: (n: number) => void): Promise<void> {
  for (let i = 1; i <= 5; i++) { await wait(0); progress((file.size * i) / 5); }
  put(path, f(baseOf(path), file.size, '2026-11-01'));
}

const t = (day: string, time: string, path: string, bytes: number, o: Partial<Transfer> = {}): Transfer => ({ at: at(time, day).toISOString(), who: 'alice', from: '100.64.0.22', received: true, path, bytes, via: 'SFTP', ...o });
const scan = { who: 'media', from: '192.0.2.40', via: 'FTPS' as const };
export const transfers = (): Promise<Transfer[]> => wait([
  t('2026-11-01', '19:52', '/srv/media/Scans/scan_0412.pdf', 1.8e6, scan), t('2026-11-01', '19:51', '/srv/media/Scans/scan_0411.pdf', 2.1e6, scan),
  t('2026-11-01', '14:07', '/home/alice/recipes-backup.zip', 38e6, { received: false }), t('2026-11-01', '11:30', '/srv/media/Other video/holiday-2026.mkv', 4.2e9),
  t('2026-10-31', '22:15', join(S1, 'Blue Planet S01E03.mkv'), 1.6e9, { failed: true }), t('2026-10-31', '21:40', '/srv/media/Music/album-art.zip', 112e6),
  t('2026-10-31', '10:02', '/srv/media/Other video/garden.mkv', 2.7e9), t('2026-10-30', '18:20', '/srv/media/Music/live-set.flac', 780e6), t('2026-10-30', '18:44', '/home/alice/Projects/plans.zip', 190e6, { received: false }),
  t('2026-10-29', '20:10', '/srv/media/Movies/Night Train.mkv', 4.1e9), t('2026-10-29', '21:05', '/srv/media/Movies/Harbour.mkv', 1.4e9), t('2026-10-29', '22:00', '/srv/media/Movies/Night Train.mkv', 310e6, { received: false }),
  t('2026-10-27', '09:12', '/srv/media/Books/Garden notes.epub', 3.4e6, { received: false }), t('2026-10-27', '09:15', '/srv/media/Music/session.flac', 240e6),
  t('2026-10-26', '08:30', '/srv/media/Other video/snow.mp4', 1.1e9), t('2026-10-26', '08:41', '/srv/media/Other video/snow-2.mp4', 90e6, { received: false }),
]);
