// The file manager's calls. Looking and changing go to the server as
// actions; a file's contents go straight through the gateway.
import { api, ApiError, mode } from '../api.svelte';
import { pollCommand, type Command } from '../state/poll';
import type { ActionReq } from '../state/send';
import * as demo from '../demo/files';
import type { Listing, Places, Sizes, Sort } from './files';
import type { Transfer } from './transfers';

/** Why the server refused, as a sentence. A path or a quoted name at the start stays as it is. */
const said = (error: string | undefined): string => (error ? error[0].toUpperCase() + error.slice(1) : `${mode.server} didn't answer`);

/** Asks the server something, and gives its answer or throws why not. */
async function read<T>(action: string, args?: Record<string, string>): Promise<T> {
  const { id } = await api<{ id: string }>('/api/actions', { method: 'POST', body: JSON.stringify({ action, args }) });
  const r = await pollCommand(() => api<Command>(`/api/actions/${id}`), { waitMs: 60_000, intervalMs: 300, maxErrors: 6 });
  if (r.kind === 'lost') throw new ApiError(0, 'Lost contact with the gateway');
  if (r.command.state !== 'done') throw new ApiError(409, said(r.command.error));
  return JSON.parse(r.command.output?.[0] ?? 'null') as T;
}

export const places = (): Promise<Places> => (mode.live ? read('files_places') : demo.places());
/** A folder's first 500 things in an order: the server sorts before it leaves any out. */
export const listFolder = (file: string, match = '', sort: Sort = 'name', down = false): Promise<Listing> =>
  mode.live ? read('files_list', { file, ...(match ? { match } : {}), ...(sort !== 'name' || down ? { sort } : {}), ...(down ? { down: '1' } : {}) }) : demo.list(file, match);

/** How much a folder and each folder in it hold. The server counts for up to half a minute. */
export const folderSizes = (path: string, signal: AbortSignal): Promise<Sizes> => (mode.live ? api('/api/files/sizes?path=' + encodeURIComponent(path), { signal }) : demo.sizes(path));

export interface Progress { done: number; size: number; ended?: boolean; renamed?: boolean; skipped?: number; left?: number; error?: string }

/** Copies or moves something to a whole new path, on any disk. */
export async function copy(from: string, to: string, move: boolean, progress: (p: Progress) => void, signal: AbortSignal): Promise<Progress> {
  if (!mode.live) return demo.copy(from, to, move);
  const r = await fetch(`/api/files/copy?path=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}${move ? '&move=1' : ''}`, { method: 'POST', headers: { 'X-Cirrus-Request': '1' }, signal });
  if (!r.ok || !r.body) throw new ApiError(r.status, (await r.text()).trim() || r.statusText);
  let rest = '';
  let last: Progress = { done: 0, size: 0 };
  const lines = r.body.pipeThrough(new TextDecoderStream()).getReader();
  for (let x = await lines.read(); !x.done; x = await lines.read()) {
    const all = (rest + x.value).split('\n');
    rest = all.pop()!;
    for (const l of all) if (l) progress((last = JSON.parse(l) as Progress));
  }
  if (last.error || !last.ended) throw new ApiError(409, last.error ?? 'Lost contact with the gateway. Check Activity to see if it worked');
  return last;
}

/** Makes one change and waits for it. */
export async function change(req: ActionReq): Promise<void> {
  if (!mode.live) return demo.change(req);
  const { id } = await api<{ id: string }>('/api/actions', { method: 'POST', body: JSON.stringify(req) });
  // A folder on a slow disk can take a while to go to the deleted files.
  const r = await pollCommand(() => api<Command>(`/api/actions/${id}`), { waitMs: 5 * 60_000, intervalMs: 400, maxErrors: 6 });
  if (r.kind === 'lost') throw new ApiError(0, "Lost contact with the gateway. Check Activity to see if it worked");
  if (r.command.state !== 'done') throw new ApiError(409, said(r.command.error));
}

export const serverTransfers = async (): Promise<Transfer[]> => (mode.live ? ((await read<Transfer[] | null>('transfers')) ?? []) : demo.transfers());
export const panelTransfers = (): Promise<Transfer[]> => (mode.live ? api('/api/files/transfers') : Promise.resolve([]));

export const downloadURL = (path: string): string => '/api/files/download?path=' + encodeURIComponent(path);

/** Sends one file. XMLHttpRequest, because fetch can't tell how far it is. */
export function upload(path: string, file: File, progress: (sent: number) => void, signal: AbortSignal): Promise<void> {
  if (!mode.live) return demo.upload(path, file, progress);
  return new Promise((ok, fail) => {
    const x = new XMLHttpRequest();
    x.open('PUT', '/api/files/upload?path=' + encodeURIComponent(path));
    x.setRequestHeader('X-Cirrus-Request', '1');
    x.upload.onprogress = (e) => progress(e.loaded);
    x.onload = () => (x.status < 300 ? ok() : fail(new ApiError(x.status, x.responseText.trim() || x.statusText)));
    x.onerror = () => fail(new ApiError(0, 'The connection to the gateway broke'));
    x.onabort = () => fail(new ApiError(0, 'Stopped'));
    signal.addEventListener('abort', () => x.abort());
    x.send(file);
  });
}
