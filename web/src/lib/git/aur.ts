// AUR packages: a release's packages, looked over and submitted to the
// Arch User Repository (docs/BUILDS.md "AUR packages").
import { api, mode } from '../api.svelte';
import * as demo from '../demo/aur';
import type { FileDiff } from './api';

/** A package a build kept with its release. */
export interface AurPackage { name: string; version: string; submitted?: string; who?: string; commit?: string }
/** One as it would be submitted. */
export interface AurView {
  name: string;
  version: string;
  /** The AUR's version; none for a package that isn't there yet. */
  now?: string;
  /** The AUR's newest commit, which a submission must still find there. */
  base: string;
  /** The AUR has these files already. */
  same: boolean;
  /** What keeps it from being submitted. */
  problems: string[];
  notes: string[];
  files: FileDiff[];
  truncated: boolean;
  /** Who the commit will be by. */
  by: string;
  /** The server has a key to submit with. */
  key: boolean;
}
export interface AurKey { line: string; fingerprint: string; created: string }

export const aurPage = (pkg: string): string => `https://aur.archlinux.org/packages/${encodeURIComponent(pkg)}`;
export const lookAur = (repo: string, id: string, pkg: string): Promise<AurView> =>
  mode.live ? api(`/api/git/repos/${encodeURIComponent(repo)}/releases/${encodeURIComponent(id)}/aur/${encodeURIComponent(pkg)}`) : demo.lookAur(pkg);

const key = (method: string) => api<{ key: AurKey | null }>('/api/git/aur-key', { method }).then((v) => v.key);
export const getAurKey = (): Promise<AurKey | null> => (mode.live ? key('GET') : Promise.resolve(null));
export const createAurKey = (): Promise<AurKey | null> => key('POST');
export const deleteAurKey = (): Promise<AurKey | null> => key('DELETE');
