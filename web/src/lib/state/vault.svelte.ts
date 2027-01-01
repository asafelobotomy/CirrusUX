// The CirrusUX Vault's state (docs/SECRETS.md): what is kept, never a value,
// and the one time an app's password is shown.
import { api, mode } from '../api.svelte';
import { refreshSoon } from '../sync.svelte';
import { now } from '../time.svelte';
import type { Secret } from '../vault/describe';
import { d3, offline, sendAction } from './send';
import { demoPassword, isInstalled, store } from './store.svelte';
import { ask } from './ui.svelte';

interface Doc { secrets: Secret[]; /** The server said what it keeps. */ server: boolean; /** There is a key to lock with. */ locks: boolean }

export const vault = $state<Doc & { loaded: boolean; error: string }>({ secrets: [], server: true, locks: true, loaded: false, error: '' });

let demo: Secret[] = [
  { kind: 'app', name: 'db', for: 'Immich', app: 'immich', removed: true, made: '2026-09-12T18:00:00Z' },
  { kind: 'registry', name: 'token', for: 'ghcr.io/example', user: 'example', made: '2026-10-29T10:00:00Z' },
  { kind: 'proton', name: 'token', made: '2026-10-20T18:00:00Z' },
  { kind: 'copy', name: 'ssh-key', for: 'nas.example.net:backups', made: '2026-10-11T09:00:00Z' },
  { kind: 'build', name: 'DEPLOY_KEY', for: 'notes' }, { kind: 'github', name: 'token' },
  { kind: 'setting', name: 'CIRRUS_AGENT_TOKEN', for: 'agent.env' }, { kind: 'key', name: 'terminal-key' }, { kind: 'key', name: 'build-signing-key' },
];

export async function loadVault(): Promise<void> {
  if (!mode.live) {
    Object.assign(vault, { secrets: [...store.logins, ...demo], loaded: true });
    return;
  }
  try {
    Object.assign(vault, await api<Doc>('/api/vault'), { loaded: true, error: '' });
  } catch (e) {
    vault.error = (e as Error).message;
  }
}

export const loginOf = (app: string): Secret | undefined => store.logins.find((l) => l.app === app);
/** Passwords their owner hasn't seen yet. */
export const waitingLogins = (): Secret[] => store.logins.filter((l) => !l.shown && isInstalled(l.app ?? ''));

/** Gets an app's password, the one time there is. Whoever calls shows it and lets go of it. */
export async function showPassword(app: string): Promise<{ user: string; password: string }> {
  if (!mode.live) {
    store.logins = store.logins.map((l) => (l.app === app ? { ...l, shown: now().toISOString() } : l));
    return { user: loginOf(app)?.user ?? '', password: 'demoPasswordOpensNothing' };
  }
  try {
    return await api(`/api/vault/apps/${encodeURIComponent(app)}/show`, { method: 'POST' });
  } finally {
    refreshSoon();
  }
}

export function confirmNewPassword(app: { id: string; name: string }): void {
  if (offline('app_password')) return;
  ask({
    title: `Give ${app.name} a new password?`,
    body: `The old password stops working and ${app.name} restarts. You can then see the new one, once. If ${app.name} doesn't start, the old one comes back.${d3()}`,
    command: `cirrusux-helper app-job (password ${app.id})`,
    noUndo: "The old password can't be brought back.",
    confirmLabel: 'New password',
    danger: true,
    changelog: `Started giving ${app.name} a new password`,
    run: () => {
      if (!mode.live) return demoPassword(app);
      void sendAction({ action: 'app_password', args: { app: app.id } }, `Started giving ${app.name} a new password`).then(() => refreshSoon());
    },
  });
}

/** Deletes what is kept for an app that was removed. */
export function confirmForget(v: Secret): void {
  if (!v.app || offline('vault_forget')) return;
  const app = v.app;
  ask({
    title: `Delete what is kept for ${v.for ?? app}?`,
    body: `${v.for ?? app} was removed. Its archived folder and its backups may not run again without these secrets, for example where they hold a database with its own password.${d3()}`,
    command: `cirrusux-helper vault-forget ${app}`,
    confirmLabel: 'Delete for good',
    danger: true,
    typed: app,
    changelog: `Deleted the secrets kept for ${v.for ?? app}`,
    run: () => {
      if (!mode.live) {
        demo = demo.filter((x) => x.app !== app);
        return void loadVault();
      }
      void sendAction({ action: 'vault_forget', args: { app, confirm: app } }, `Deleted the secrets kept for ${v.for ?? app}`).then(() => refreshSoon()).then(() => setTimeout(() => void loadVault(), 3000));
    },
  });
}
