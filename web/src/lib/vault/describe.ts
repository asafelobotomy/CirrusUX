// What each secret in the CirrusUX Vault is, in words (docs/SECRETS.md). No
// imports that need a browser, so the unit tests run it directly.
import type { Route } from '../state/ui.svelte';

/** A stored secret, never its value (gateway.VaultItem). */
export interface Secret {
  kind: string; name: string; for?: string; made?: string;
  app?: string; removed?: boolean;
  /** The owner signs in to the app with it. shown: when they saw it. */
  login?: boolean; user?: string; shown?: string;
  /** Not locked yet. */
  open?: boolean;
  /** Locked with another key: it can't be used. */
  lost?: boolean;
}

export interface Line { title: string; detail: string; to?: { route: Route; sub?: string }; }

const SETTINGS: Record<string, string> = {
  CIRRUS_AGENT_TOKEN: 'The key between panel and server', ASSISTANT_API_KEY: "The assistant's model key",
  HTTPS_PROXY: "The proxy's password", HTTP_PROXY: "The proxy's password", ROUTER_PROXY: "The router's proxy password", ROUTER_PASSWORD: "The router's password",
};
const KEYS: Record<string, Line> = {
  mcp: { title: 'Key for connected apps', detail: 'Checks who an app is', to: { route: 'connected-apps' } },
  'build-signing-key': { title: 'Build signing key', detail: 'Signs what builds make', to: { route: 'builds' } },
  'terminal-key': { title: "The terminal's SSH key", detail: 'Opens the Terminal page', to: { route: 'terminal' } },
  'local-tls-key': { title: "The local address's key", detail: 'For its HTTPS certificate' },
  'aur-key': { title: 'AUR key', detail: 'Submits packages to the AUR', to: { route: 'git' } },
};

export function describe(v: Secret): Line {
  const who = v.for ?? '';
  switch (v.kind) {
    case 'app':
      return v.removed
        ? { title: `${who}: ${v.name}`, detail: 'Removed. Kept for its archived data' }
        : { title: v.login ? `${who}: sign-in password` : `${who}: ${v.name}`, detail: v.login ? (v.user ? `Sign in as ${v.user}` : 'No user name needed') : 'The app uses it by itself', to: { route: 'apps', sub: v.app } };
    case 'registry': return { title: `Token for ${who}`, detail: `Downloads private images as ${v.user}` };
    case 'copy': return { title: v.name === 'ssh-key' ? 'SSH key for backup copies' : 'Bucket key for backup copies', detail: who ? `For ${who}` : 'Copies are off', to: { route: 'backups' } };
    case 'proton': return { title: 'Proton Pass access token', detail: 'Reads the vaults you chose, to copy them', to: { route: 'backups' } };
    case 'setting': return { title: SETTINGS[v.name] ?? v.name, detail: `${v.name} in ${who}` };
    case 'build': return { title: `${who}: ${v.name}`, detail: 'Build secret', to: { route: 'git', sub: `${who}/builds` } };
    case 'github': return { title: who ? `GitHub token for ${who}` : 'GitHub token', detail: 'Copies repositories to GitHub', to: { route: 'git', sub: who } };
    case 'model': return { title: `Key for ${who}`, detail: 'Language model', to: { route: 'models' } };
    case 'webhook': return { title: `${who || 'Webhook'}: webhook ${v.name === 'url' ? 'address' : 'secret'}`, detail: v.name === 'url' ? 'The address can hold a key' : 'Signs its messages', to: { route: 'git', sub: who } };
    case 'notices': return { title: 'Address for notices', detail: 'The address can hold a key', to: { route: 'notices' } };
    case 'two-step': return { title: `Two-step codes for ${who}`, detail: 'Checks the codes from your phone', to: { route: 'my-sign-in' } };
    case 'key': return KEYS[v.name] ?? { title: v.name, detail: 'Made by CirrusUX' };
  }
  return { title: v.name, detail: who };
}

/** The Vault's cards, in order; a kind no card names goes in the last. */
export const GROUPS: { title: string; subtitle: string; kinds: string[] }[] = [
  { title: 'Apps', subtitle: 'Made by CirrusUX, or typed for private images.', kinds: ['app', 'registry'] },
  { title: 'Proton Pass', subtitle: '', kinds: ['proton'] },
  { title: 'Backups', subtitle: 'For the copies in a second place.', kinds: ['copy'] },
  { title: 'Code', subtitle: 'For builds, GitHub and webhooks.', kinds: ['build', 'github', 'webhook'] },
  { title: 'System', subtitle: 'What CirrusUX itself signs in and signs with.', kinds: ['setting', 'two-step', 'model', 'notices', 'key'] },
];

export function grouped(list: Secret[]): { title: string; subtitle: string; secrets: Secret[] }[] {
  const known = new Set(GROUPS.flatMap((g) => g.kinds));
  return GROUPS.map((g, i) => ({
    title: g.title, subtitle: g.subtitle,
    secrets: list.filter((v) => g.kinds.includes(v.kind) || (i === GROUPS.length - 1 && !known.has(v.kind)))
      .sort((a, b) => g.kinds.indexOf(a.kind) - g.kinds.indexOf(b.kind) || describe(a).title.localeCompare(describe(b).title)),
  }));
}
