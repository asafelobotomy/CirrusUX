// What went wrong while nobody was looking (docs/NOTICES.md).
import { api, mode } from '../api.svelte';
import { now } from '../time.svelte';

export type Kind = 'server' | 'backup' | 'app' | 'disk' | 'security' | 'build' | 'copy' | 'pull' | 'health';
export interface Notice { id: number; time: string; kind: Kind; repo?: string; title: string; text?: string; link?: string; read?: boolean }
export interface NoticesView {
  list: Notice[];
  unread: number;
  /** Where notices are also posted: only the host, never the full address. */
  host?: string;
  format?: 'ntfy' | 'json';
  sendError?: string;
  /** Kinds that can be turned off, and those that are. */
  kinds: Kind[];
  off: Kind[];
}

/** A kind's switch: what it is called, and what it covers. */
export const KINDS: Record<Kind, { label: string; hint: string; git?: boolean }> = {
  server: { label: 'Server', hint: 'It stops reporting.' },
  backup: { label: 'Backups', hint: "One fails or doesn't run." },
  app: { label: 'Apps', hint: "One stops or doesn't answer." },
  disk: { label: 'Disks', hint: 'One is almost full, or failing.' },
  security: { label: 'Security', hint: 'An infected file, or a missing firewall rule.' },
  build: { label: 'Builds', hint: 'One fails.', git: true },
  copy: { label: 'Repository copies', hint: 'One stops working.', git: true },
  pull: { label: 'Timed imports', hint: 'One stops working.', git: true },
  health: { label: 'Repository health', hint: 'A check finds damage.', git: true },
};

const demo: NoticesView = {
  kinds: Object.keys(KINDS) as Kind[], off: [], unread: 1,
  list: [
    { id: 2, time: new Date(now().getTime() - 3 * 3600_000).toISOString(), kind: 'app', title: 'jellyfin has stopped', text: 'On homeserver. Its log may say why.', link: '#/installed' },
    { id: 1, time: new Date(now().getTime() - 50 * 3600_000).toISOString(), kind: 'build', repo: 'notes', title: 'A build of notes failed on main', text: 'step test: exit 1', link: '#/builds', read: true },
  ],
};

const put = (path: string, body: unknown): Promise<NoticesView> => api(path, { method: 'PUT', body: JSON.stringify(body) });

export const getNotices = (): Promise<NoticesView> => (mode.live ? api('/api/notices') : Promise.resolve(structuredClone(demo)));
export const readNotices = (): Promise<NoticesView> => api('/api/notices/read', { method: 'POST' });
export const testNotices = (): Promise<NoticesView> => api('/api/notices/test', { method: 'POST' });
export const putNoticeAddress = (url: string, format: string): Promise<NoticesView> => put('/api/notices/address', { url, format });
export const deleteNoticeAddress = (): Promise<NoticesView> => api('/api/notices/address', { method: 'DELETE' });
export const putNoticeKinds = (off: Kind[]): Promise<NoticesView> => put('/api/notices/kinds', { off });
