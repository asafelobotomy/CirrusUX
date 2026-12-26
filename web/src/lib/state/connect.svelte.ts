// The Connected apps page's state: desktop apps whose models use this
// server (docs/MCP.md). Only an owner sees it.
import { api, mode } from '../api.svelte';
import { toast } from './ui.svelte';

/** look: read only. full: everything the tools offer, commands included. */
export type May = 'look' | 'full';
export interface ConnectedApp {
  id: string; name: string; may: May;
  /** It was given a key, rather than signing in. */
  key: boolean;
  created: string; lastUsed?: string; expires?: string; ended: boolean;
}
interface Doc {
  on: boolean; url: string; account: string; terminal: boolean; apps: ConnectedApp[];
  /** The address's certificate is one no app trusts by itself. */
  selfSigned: boolean;
  publicKey?: string;
}

export const connect = $state<Doc & { loaded: boolean }>({ loaded: false, on: false, url: '', account: '', terminal: false, apps: [], selfSigned: false });

const DEMO: Doc = {
  on: true, url: 'https://cirrus.example.ts.net/mcp', account: 'alice', terminal: true, selfSigned: false,
  publicKey: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIdemoPanelKey cirrusux-terminal@gateway',
  apps: [
    { id: 'demo-1', name: 'LM Studio', may: 'full', key: false, created: '2026-10-20T18:00:00Z', lastUsed: '2026-11-01T11:20:00Z', ended: false },
    { id: 'demo-2', name: 'Laptop script', may: 'look', key: true, created: '2026-10-02T09:00:00Z', expires: '2026-12-31T09:00:00Z', ended: false },
  ],
};

export async function loadConnect(): Promise<void> {
  if (!mode.live) {
    if (!connect.loaded) Object.assign(connect, structuredClone(DEMO), { loaded: true });
    return;
  }
  try {
    Object.assign(connect, await api<Doc>('/api/mcp'), { loaded: true });
  } catch (e) {
    toast((e as Error).message, 'warn');
  }
}

/** Runs a change, reloads, and says why it failed, if it did. */
async function change(run: () => Promise<unknown>, demo: () => void): Promise<boolean> {
  if (!mode.live) {
    demo();
    return true;
  }
  try {
    await run();
    return true;
  } catch (e) {
    toast((e as Error).message, 'warn');
    return false;
  } finally {
    await loadConnect();
  }
}

const put = (path: string, body: object) => () => api(path, { method: 'PUT', body: JSON.stringify(body) });

export const setOn = (on: boolean) => change(put('/api/mcp', { on }), () => (connect.on = on));
export const setAccount = (account: string) => change(put('/api/mcp', { account }), () => (connect.account = account));
export const setMay = (a: ConnectedApp, may: May) =>
  change(put(`/api/mcp/apps/${a.id}`, { may }), () => (connect.apps = connect.apps.map((x) => (x.id === a.id ? { ...x, may } : x))));
export const disconnect = (a: ConnectedApp) =>
  change(() => api(`/api/mcp/apps/${a.id}`, { method: 'DELETE' }), () => (connect.apps = connect.apps.filter((x) => x.id !== a.id)));

/** Tries the account commands run as. */
export async function checkAccount(): Promise<{ ok: boolean; error?: string }> {
  if (!mode.live) return { ok: true };
  try {
    return await api('/api/mcp/check', { method: 'POST' });
  } catch (e) {
    return { ok: false, error: (e as Error).message };
  }
}

/** Makes a key for an app. The key is only ever told here. */
export async function makeKey(name: string, may: May, days: number): Promise<string> {
  if (!mode.live) {
    connect.apps.push({ id: `demo-${Date.now()}`, name, may, key: true, created: new Date().toISOString(), ended: false });
    return 'cxm_demo-key-that-opens-nothing';
  }
  const r = await api<{ secret: string }>('/api/mcp/apps', { method: 'POST', body: JSON.stringify({ name, may, days }) });
  await loadConnect();
  return r.secret;
}
