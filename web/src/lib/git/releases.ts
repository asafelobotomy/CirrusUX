// Releases: a tag with a title, notes and files to download, kept on the
// gateway beside the repository (docs/GIT.md). Demo mode shows samples.
import { api, ApiError, mode } from '../api.svelte';
import * as demo from '../demo/releases';
import type { AurPackage } from './aur';

export interface ReleaseFile { id: string; name: string; size: number; sha256: string; added: string; who: string }
export interface Release {
  id: string;
  tag: string;
  /** Where a draft's tag will be made. */
  target?: string;
  commit?: string;
  title: string;
  notes: string;
  /** The notes were written from the commits, not by a person. */
  notesWritten?: boolean;
  draft: boolean;
  prerelease: boolean;
  who: string;
  created: string;
  published?: string;
  /** The build that made it. */
  build?: string;
  files: ReleaseFile[];
  /** Its copy on GitHub: whether one is wanted, and how it went. */
  github?: { want: boolean; url?: string; error?: string; at?: string };
  /** AUR packages of this version, to submit (aur.ts). */
  aur?: AurPackage[];
  latest?: boolean;
  tagGone?: boolean;
  tagMoved?: boolean;
}
/** What a new release, or a change to one, asks for. */
export interface ReleaseAsk { tag?: string; target?: string; message?: string; title?: string; notes?: string; draft?: boolean; prerelease?: boolean; github?: boolean }

const at = (repo: string, id = '') => `/api/git/repos/${encodeURIComponent(repo)}/releases${id && '/' + encodeURIComponent(id)}`;

export const listReleases = (repo: string): Promise<Release[]> => (mode.live ? api(at(repo)) : demo.listReleases(repo));
export const createRelease = (repo: string, a: ReleaseAsk): Promise<Release> => api(at(repo), { method: 'POST', body: JSON.stringify(a) });
export const changeRelease = (repo: string, id: string, a: ReleaseAsk): Promise<Release> => api(at(repo, id), { method: 'PUT', body: JSON.stringify(a) });
export const releaseToGitHub = (repo: string, id: string): Promise<Release> => api(at(repo, id) + '/github', { method: 'POST' });
export const releaseFileUrl = (repo: string, id: string, file: string): string => at(repo, id) + '/files/' + encodeURIComponent(file);
export const writtenNotes = (repo: string, tag: string, target: string): Promise<{ notes: string }> =>
  mode.live ? api(`/api/git/repos/${encodeURIComponent(repo)}/release-notes?` + new URLSearchParams({ tag, target })) : demo.writtenNotes();

/** Adds one file. XMLHttpRequest, because fetch can't tell how far it is. */
export function addReleaseFile(repo: string, id: string, file: File, progress: (sent: number) => void): Promise<void> {
  return new Promise((ok, fail) => {
    const x = new XMLHttpRequest();
    x.open('PUT', releaseFileUrl(repo, id, file.name));
    x.setRequestHeader('X-Cirrus-Request', '1');
    x.upload.onprogress = (e) => progress(e.loaded);
    x.onload = () => (x.status < 300 ? ok() : fail(new ApiError(x.status, x.responseText.trim() || x.statusText)));
    x.onerror = () => fail(new ApiError(0, 'The connection to the gateway broke'));
    x.send(file);
  });
}
