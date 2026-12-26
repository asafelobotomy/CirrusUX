// The defaults for new apps, from the gateway (apps_defaults.go).
import { api, mode } from '../api.svelte';
import type { AppDefaults } from '../catalogue';

export const defaults = $state({ now: null as AppDefaults | null, error: '' });

/** Demo mode: two disks, and folders as a small home server has them. */
const demo = (): AppDefaults => ({
  folders: [
    { key: 'media', label: 'Films and series', folder: '/srv/media', set: false },
    { key: 'music', label: 'Music', folder: '/srv/media/Music', set: false },
    { key: 'books', label: 'Books', folder: '/srv/media/Books', set: false },
    { key: 'audiobooks', label: 'Audiobooks', folder: '/srv/media/Audiobooks', set: false },
    { key: 'podcasts', label: 'Podcasts', folder: '/srv/media/podcasts', set: false },
    { key: 'photos', label: 'Photos', folder: '/srv/media/photos', set: false },
    { key: 'data', label: 'Downloads and library', folder: '/srv/media', set: false },
    { key: 'sync', label: 'Synced files', folder: '/srv/media/sync', set: false },
  ],
  places: [
    { path: '/srv/cirrusux/apps', free: 181e9, backedUp: true },
    { path: '/mnt/storage/apps', free: 554e9 },
  ],
  data: '/srv/cirrusux/apps',
  cache: '/srv/cirrusux/apps',
});

export async function loadDefaults(): Promise<void> {
  if (!mode.live) {
    defaults.now ??= demo();
    return;
  }
  try {
    defaults.now = await api<AppDefaults>('/api/apps/defaults');
    defaults.error = '';
  } catch (e) {
    defaults.error = (e as Error).message;
  }
}

/** Saves them. A folder left empty goes back to the suggestion. */
export async function saveDefaults(folders: Record<string, string>, data: string, cache: string): Promise<void> {
  if (!mode.live) {
    const fresh = demo();
    defaults.now = { ...fresh, data, cache, folders: fresh.folders.map((f) => ({ ...f, folder: folders[f.key] || f.folder, set: !!folders[f.key] })) };
    return;
  }
  defaults.now = await api<AppDefaults>('/api/apps/defaults', { method: 'PUT', body: JSON.stringify({ folders, data, cache }) });
}
