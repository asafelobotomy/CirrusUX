// The Command line page's state: the keys of the cirrusux tool
// (docs/CLI.md). Only an owner sees it.
import { api, mode } from '../api.svelte';
import { toast } from './ui.svelte';
import type { May } from './connect.svelte';

export interface CLIKey {
  id: string; name: string; may: May;
  /** It came from signing in with the browser, rather than made here. */
  signedIn: boolean;
  created: string; lastUsed?: string; expires?: string; ended: boolean;
}
interface Doc {
  url: string; keys: CLIKey[];
  /** Of the address's certificate, where no authority vouches for it. */
  fingerprint?: string;
}

export const cli = $state<Doc & { loaded: boolean }>({ loaded: false, url: '', keys: [] });

const DEMO: Doc = {
  url: 'https://cirrus.example.ts.net',
  keys: [
    { id: 'demo-1', name: 'laptop', may: 'full', signedIn: true, created: '2026-10-20T18:00:00Z', lastUsed: '2026-11-01T11:20:00Z', expires: '2026-12-01T11:20:00Z', ended: false },
    { id: 'demo-2', name: 'Backup script', may: 'look', signedIn: false, created: '2026-10-02T09:00:00Z', expires: '2026-12-31T09:00:00Z', ended: false },
  ],
};

export async function loadCLI(): Promise<void> {
  if (!mode.live) {
    if (!cli.loaded) Object.assign(cli, structuredClone(DEMO), { loaded: true });
    return;
  }
  try {
    Object.assign(cli, { fingerprint: undefined }, await api<Doc>('/api/cli'), { loaded: true });
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

async function change(run: () => Promise<unknown>, demo: () => void): Promise<void> {
  if (!mode.live) return demo();
  try {
    await run();
  } catch (e) {
    toast((e as Error).message, 'warn');
  } finally {
    await loadCLI();
  }
}

export const setKeyMay = (k: CLIKey, may: May) =>
  change(
    () => api(`/api/cli/keys/${k.id}`, { method: 'PUT', body: JSON.stringify({ may }) }),
    () => (cli.keys = cli.keys.map((x) => (x.id === k.id ? { ...x, may } : x))),
  );
export const removeKey = (k: CLIKey) =>
  change(() => api(`/api/cli/keys/${k.id}`, { method: 'DELETE' }), () => (cli.keys = cli.keys.filter((x) => x.id !== k.id)));

/** Makes a key. It is only ever told here. */
export async function makeCLIKey(name: string, may: May, days: number): Promise<string> {
  if (!mode.live) {
    cli.keys.push({ id: `demo-${Date.now()}`, name, may, signedIn: false, created: new Date().toISOString(), ended: false });
    return 'cxl_demo-key-that-opens-nothing';
  }
  const r = await api<{ secret: string }>('/api/cli/keys', { method: 'POST', body: JSON.stringify({ name, may, days }) });
  await loadCLI();
  return r.secret;
}
