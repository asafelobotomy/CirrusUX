// Gateway API client. Every state-changing call carries X-Cirrus-Request,
// which the gateway requires as CSRF protection.
import { gatewayAfterFailure, offlineFromResponse, parseBody, requestHeaders } from './apiCore';

export const mode = $state({
  /** true when a gateway answered; false runs the demo with sample data. */
  live: false,
  user: '',
  dev: false,
  /** The managed server's name, and the host its apps open on. */
  server: 'homeserver',
  serverHost: 'homeserver',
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
  assistant: { enabled: true, name: 'Assistant' },
  /** Modules the server has (sleep, stay-awake, backup, av, security, egress); demo has all. */
  features: ['sleep', 'stay-awake', 'backup', 'av', 'security', 'egress', 'apps', 'os', 'storage', 'access'] as string[],
  /** Git hosting is on (CIRRUS_GIT on the gateway). */
  git: true,
  /** The browser terminal is on (CIRRUS_TERMINAL on the gateway). */
  terminal: true,
  /** The gateway's version, e.g. "0.1.0 (a1b2c3d)". */
  version: '',
  /** Showing answers the service worker saved, because the gateway is out of reach. */
  offline: false,
});

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(path, { ...init, headers: requestHeaders(init), credentials: 'same-origin', cache: 'no-store' });
  const off = offlineFromResponse(init.method, res);
  if (off !== null) mode.offline = off;
  if (!res.ok) throw new ApiError(res.status, (await res.text()).trim() || res.statusText);
  return parseBody<T>(await res.text());
}

/** Whether the server has a module. */
export const has = (mod: string): boolean => mode.features.includes(mod);

/** The server sleeps: a split setup with a sleep module. */
export const sleeps = (): boolean => mode.setup === 'split' && has('sleep');

interface Me {
  user: string; dev: boolean; version: string; server: string; serverHost: string; gateway: string;
  setup: 'single' | 'split'; tz: string; wake: boolean; wakeVia?: string; assistant: { enabled: boolean; name: string };
  git?: boolean;
  terminal?: boolean;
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
      live: true, user: me.user, dev: me.dev, version: me.version, server: me.server, serverHost: me.serverHost,
      gateway: me.gateway, setup: me.setup, tz: me.tz || 'UTC', wake: me.wake, wakeVia: me.wakeVia ?? 'wol', assistant: me.assistant,
      features: [], git: me.git ?? false, terminal: me.terminal ?? false,
    });
    return 'live';
  } catch (err) {
    if (!import.meta.env.PROD || gatewayAfterFailure(err) === 'demo') return 'demo';
    return { unreachable: err instanceof ApiError ? `${err.status}: ${err.message}`.slice(0, 200) : 'no answer' };
  }
}
