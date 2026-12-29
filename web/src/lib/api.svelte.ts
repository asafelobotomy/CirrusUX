// Gateway API client. Every state-changing call carries X-Cirrus-Request,
// which the gateway requires as CSRF protection.
import { FULL, reaches, type Area, type Perms, type PersonFolder, type Role } from './people/people';
import { gatewayAfterFailure, offlineFromResponse, parseBody, requestHeaders } from './apiCore';
import { keepPage } from './afterSignin';

export const mode = $state({
  /** true when a gateway answered; false runs the demo with sample data. */
  live: false,
  user: '',
  dev: false,
  /** The managed server's name, and the host its apps open on. */
  server: 'homeserver',
  serverHost: 'homeserver',
  hostSet: false,
  /** The machine the gateway runs on (split setup). */
  gateway: 'gateway',
  /** single: one machine that doesn't sleep; split: a sleeping server and an always-on gateway. */
  setup: 'split' as 'single' | 'split',
  /** IANA time zone every time is shown in. */
  tz: 'Europe/London',
  /** A wake method is set up. */
  wake: true,
  /** How the gateway wakes the server: wol (a magic packet) or command. */
  wakeVia: 'wol',
  /** logs: it may also read log lines someone picks. */
  assistant: { enabled: true, name: 'Assistant', logs: true } as { enabled: boolean; name: string; logs?: boolean },
  /** Modules the server has (sleep, stay-awake, backup, av, security, egress); demo has all. */
  features: ['sleep', 'stay-awake', 'backup', 'av', 'security', 'egress', 'apps', 'os', 'storage', 'files', 'access', 'disks', 'backup-copy', 'restore', 'passwords'] as string[],
  /** Git hosting is on (CIRRUS_GIT on the gateway). */
  git: true,
  /** git can't sign in the way this person did, so it needs an access token. */
  gitToken: false,
  /** Why git runs without its sandbox there, '' when it has it. */
  gitNoSandbox: '',
  /** The browser terminal is on (CIRRUS_TERMINAL on the gateway). */
  terminal: true,
  /** The gateway's version, e.g. "0.1.0 (a1b2c3d)". */
  version: '',
  /** Showing answers the service worker saved, because the gateway is out of reach. */
  offline: false,
  /** Signed in with the password of the gateway's local address, which can sign out. */
  local: false,
  /** The local address with the certificate the gateway made itself, which no browser trusts. */
  ownCert: false,
  /** The panel is for one person, its owner: nobody can be added. */
  onePerson: true,
  /** What the signed-in person is called, and what they may do. The gateway
   *  decides; the panel only leaves out what would be refused. */
  name: '',
  role: 'owner' as Role,
  may: { ...FULL } as Perms,
  folders: [] as PersonFolder[],
  /** Actions this person may never take. */
  cannot: [] as string[],
});

/** Whether the signed-in person has at least a level in an area. */
export const can = (area: Area, level: string): boolean => reaches(area, mode.may[area], level);
export const isOwner = (): boolean => mode.role === 'owner';

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(path, { ...init, headers: requestHeaders(init), credentials: 'same-origin', cache: 'no-store' });
  const off = offlineFromResponse(init.method, res);
  if (off !== null) mode.offline = off;
  // The local address answers this when the session has ended: sign in again.
  const signin = res.status === 401 ? res.headers.get('X-Cirrus-Signin') : null;
  if (signin === '/signin') {
    keepPage(location.hash, sessionStorage); // to land on the same page afterwards
    location.assign(signin);
  }
  if (!res.ok) throw new ApiError(res.status, (await res.text()).trim() || res.statusText);
  return parseBody<T>(await res.text());
}

/** Whether the server has a module. */
export const has = (mod: string): boolean => mode.features.includes(mod);

/** The server sleeps: a split setup with a sleep module. */
export const sleeps = (): boolean => mode.setup === 'split' && has('sleep');

interface Me {
  user: string; dev: boolean; version: string; server: string; serverHost: string; hostSet?: boolean; gateway: string;
  setup: 'single' | 'split'; tz: string; wake: boolean; wakeVia?: string; assistant: { enabled: boolean; name: string; logs?: boolean };
  git?: boolean;
  gitNoSandbox?: string;
  terminal?: boolean;
  local?: boolean;
  ownCert?: boolean;
  gitToken?: boolean;
  onePerson?: boolean;
  name?: string;
  role?: Role;
  may?: Perms;
  folders?: PersonFolder[] | null;
  cannot?: string[];
}

/**
 * Looks for a gateway: live with one, demo on a static host. A built panel
 * whose gateway can't answer is unreachable, with why; in development that
 * is the demo too, since there's often no gateway running.
 */
export async function detectGateway(): Promise<'live' | 'demo' | { unreachable: string }> {
  try {
    const me = await api<Me>('/api/me');
    Object.assign(mode, {
      live: true, user: me.user, dev: me.dev, version: me.version, server: me.server, serverHost: me.serverHost, hostSet: me.hostSet ?? false,
      gateway: me.gateway, setup: me.setup, tz: me.tz || 'UTC', wake: me.wake, wakeVia: me.wakeVia ?? 'wol', assistant: me.assistant,
      features: [], git: me.git ?? false, gitToken: me.gitToken ?? false, gitNoSandbox: me.gitNoSandbox ?? '', terminal: me.terminal ?? false, local: me.local ?? false, ownCert: me.ownCert ?? false, onePerson: me.onePerson ?? true,
      name: me.name ?? '', role: me.role ?? 'owner', may: me.may ?? { ...FULL }, folders: me.folders ?? [], cannot: me.cannot ?? [],
    });
    return 'live';
  } catch (err) {
    if (!import.meta.env.PROD || gatewayAfterFailure(err) === 'demo') return 'demo';
    return { unreachable: err instanceof ApiError ? `${err.status}: ${err.message}`.slice(0, 200) : 'no answer' };
  }
}

/** Ends this browser's session on the local address, then shows its sign-in page. */
export async function signOut(): Promise<void> {
  await fetch('/signout', { method: 'POST', headers: { 'X-Cirrus-Request': '1' }, credentials: 'same-origin' }).catch(() => undefined);
  location.assign('/signin');
}
