// CirrusStore's catalogue as the gateway sends it: the built-in apps
// (internal/catalogue) merged with each source's (internal/gateway/cirrusstore.go).

export interface CatalogueApp {
  id: string;
  name: string;
  description: string;
  website: string;
  icon: string;
  color: string;
  group: string;
  notes?: string;
  image: string;
  tag: string;
  digest: string;
  ports: { name: string; container: number; host: number; protocol?: string; https?: boolean; main?: boolean; same?: boolean }[];
  volumes: { name: string; path: string; kind: 'config' | 'cache' | 'data' | 'media'; writable?: boolean; label?: string }[];
  devices?: { path: string; optional?: boolean; why: string; hostGroups?: string[] }[];
  env?: { name: string; value?: string; choices?: string[]; default?: string; label?: string }[];
  /** The password the server makes for signing in to it. */
  login?: { user?: string; secret: string; length?: number };
  runAsUser?: boolean;
  /** The private network it shares with other apps that name it. */
  network?: string;
  check?: { port: string; path: string };
  minMemoryMB?: number;
  /** The containers it runs beside its main one (catalogue.Service). */
  services?: { name: string; image: string; tag: string; digest: string; command?: string[]; volumes?: { name: string; path: string; kind: string }[]; env?: { name: string; value?: string }[]; runAsUser?: boolean; shmMB?: number }[];
  /** Where it comes from: 'built-in', 'cirrusstore' (official) or a third-party source. */
  source?: string;
  /** Its signed definition's serial. */
  serial?: number;
  /** Why it can't be installed (another source has its id). */
  unavailable?: string;
  /** It needs this CirrusUX version or newer: listed, but can't be installed yet. */
  needsVersion?: string;
  /** The oldest CirrusUX that can install it (from the definition). */
  minVersion?: string;
  /** It only works over HTTPS. */
  needsHTTPS?: boolean;
  /** Files written before its first start. */
  files?: { volume: string; path: string; lines: string[] }[];
  /** How long its containers may take to stop. */
  stopSeconds?: number;
}

/** What the person sees when an app needs a newer CirrusUX. */
export const needsMessage = (version: string) => `This app needs CirrusUX ${version} or newer: run sudo cirrusux-setup upgrade on the server.`;

export const BUILT_IN = 'built-in';
export const OFFICIAL = 'cirrusstore';
/** Apps the owner described themselves (store.Own). */
export const OWN = 'own';

/** An app's unique key in the merged catalogue. */
export const appKey = (a: { id: string; source?: string }) => `${a.source || BUILT_IN}/${a.id}`;

/** A source's name as the panel shows it. */
export const sourceLabel = (name?: string) => (!name || name === BUILT_IN ? 'Built in' : name === OFFICIAL ? 'CirrusStore' : name === OWN ? 'Your own' : name);

/** What a list says after an app's name about where it is from: nothing for
 *  CirrusStore's own apps, whether they came with CirrusUX or from a check. */
export const sourceNote = (name?: string) => (!name || name === BUILT_IN || name === OFFICIAL ? '' : name === OWN ? 'your own' : `from ${name}`);

/** One source as the Sources card shows it (gateway.SourceStatus). */
export interface StoreSource {
  name: string;
  url: string;
  fingerprints: string[];
  official?: boolean;
  error?: string;
  status: 'ok' | 'not-checked' | 'expired' | 'unreachable' | 'refused' | 'unusable';
  detail?: string;
  checked?: string;
  apps: number;
  /** When its cached catalogue stops being valid. */
  expires?: string;
  /** The address it came from, when not its own. */
  via?: string;
}

/** Days before a catalogue's signature ends from which the panel warns. */
export const EXPIRY_WARNING_DAYS = 30;

/** Whole days until a source's catalogue expires; null when unknown. */
export function daysLeft(s: Pick<StoreSource, 'expires'>, now: Date): number | null {
  if (!s.expires) return null;
  return Math.floor((new Date(s.expires).getTime() - now.getTime()) / 86_400_000);
}

/** The owner's choices on an app's page (catalogue.Options). */
export interface AppOptions {
  ports?: Record<string, number>;
  media?: Record<string, string>;
  env?: Record<string, string>;
  devices?: Record<string, boolean>;
  /** Data or cache folder → the disk it is on. */
  places?: Record<string, string>;
  /** The port of its HTTPS address on the tailnet; none: it has no address. */
  tailnet?: number;
  /** Its main port is open to the server itself only. */
  local?: boolean;
}

/** A free port to suggest for an app's HTTPS address. */
export function tailnetPort(taken: number[]): number {
  let port = 8444; // 8443 is often the panel's own local address
  while (taken.includes(port)) port++;
  return port;
}

/** What the server says about its tailnet (tailnet.Info). */
export interface TailnetInfo { name?: string; problem?: string }

/** The ports installed apps' pages have, on the network and the tailnet. */
export const webPorts = (installed: { mainPort: number; options?: { tailnet?: number } }[]): number[] =>
  installed.flatMap((a) => [a.mainPort, ...(a.options?.tailnet ? [a.options.tailnet] : [])]);

/** The HTTPS port to start with for an app that only works over HTTPS;
 *  undefined for any other, and while the server can't give it an address. */
export function suggestedHTTPS(app: CatalogueApp, net: TailnetInfo | undefined, taken: number[]): number | undefined {
  return app.needsHTTPS && net?.name && !net.problem ? tailnetPort([...taken, ...app.ports.map((p) => p.host)]) : undefined;
}

/** The options a page starts with: suggested ports, defaults, and a folder
 *  for each media volume and a disk for each of its own, from the owner's
 *  defaults. */
export function defaultOptions(app: CatalogueApp, mediaRoot?: string, d: AppDefaults | null = null): AppOptions {
  const o: AppOptions = { ports: {}, media: {}, env: {}, devices: {}, places: placesFor(app, d) };
  for (const p of app.ports) o.ports![p.name] = p.host;
  for (const v of app.volumes) if (v.kind === 'media') o.media![v.name] = folderFor(v.name, d, mediaRoot);
  for (const e of app.env ?? []) if (e.choices) o.env![e.name] = e.default ?? e.choices[0];
  for (const d of app.devices ?? []) if (d.optional) o.devices![d.path] = false;
  return o;
}

/** The choices an installed app runs with, as a page shows them: what the
 *  server recorded, on top of the definition's suggestions. */
export function runningOptions(app: CatalogueApp, recorded: AppOptions | undefined, mediaRoot?: string): AppOptions {
  const o = defaultOptions(app, mediaRoot);
  // Fixed once installed: the defaults of today say nothing about them.
  o.places = { ...recorded?.places };
  for (const p of app.ports) if (recorded?.ports?.[p.name] !== undefined) o.ports![p.name] = recorded.ports[p.name];
  for (const v of app.volumes) if (v.kind === 'media' && recorded?.media?.[v.name]) o.media![v.name] = recorded.media[v.name];
  for (const e of app.env ?? []) if (e.choices && recorded?.env?.[e.name] !== undefined && e.choices.includes(recorded.env[e.name])) o.env![e.name] = recorded.env[e.name];
  for (const d of app.devices ?? []) if (d.optional) o.devices![d.path] = recorded?.devices?.[d.path] ?? false;
  if (recorded?.tailnet) o.tailnet = recorded.tailnet;
  if (recorded?.local) o.local = true;
  return o;
}

/** The folders a newer definition asks for that the installed app has no
 *  choice for yet: an update sends a folder for each. */
export function newFolders(next: CatalogueApp, recorded: AppOptions | undefined, mediaRoot?: string, d: AppDefaults | null = null): Record<string, string> {
  const out: Record<string, string> = {};
  for (const v of next.volumes) if (v.kind === 'media' && !recorded?.media?.[v.name]) out[v.name] = folderFor(v.name, d, mediaRoot);
  return out;
}

/** Only what the server needs: unchanged defaults are left out. */
export function cleanOptions(app: CatalogueApp, o: AppOptions): AppOptions {
  const out: AppOptions = {};
  const ports = Object.fromEntries(Object.entries(o.ports ?? {}).filter(([k, v]) => app.ports.find((p) => p.name === k)?.host !== v));
  if (Object.keys(ports).length) out.ports = ports;
  if (Object.keys(o.media ?? {}).length) out.media = o.media;
  const env = Object.fromEntries(Object.entries(o.env ?? {}).filter(([k, v]) => app.env?.find((e) => e.name === k)?.default !== v));
  if (Object.keys(env).length) out.env = env;
  const devices = Object.fromEntries(Object.entries(o.devices ?? {}).filter(([, on]) => on));
  if (Object.keys(devices).length) out.devices = devices;
  if (Object.keys(o.places ?? {}).length) out.places = o.places;
  // An empty field isn't "off": the server refuses this port, and says why.
  if (o.tailnet !== undefined) out.tailnet = o.tailnet ?? 1;
  if (o.local) out.local = true;
  return out;
}

// ---- where new apps keep things ----

// Where new apps keep things (gateway.defaultsView): the owner's folder for
// each kind of media, and the disks for apps' data and cache.

export interface Place {
  path: string;
  /** Bytes left on its disk. */
  free: number;
  /** The nightly backup takes it. */
  backedUp?: boolean;
  /** Why it can't be used now. */
  problem?: string;
}

export interface AppDefaults {
  folders: { key: string; label: string; folder: string; set: boolean }[];
  places: Place[];
  data: string;
  cache: string;
}

/** The folder a media volume starts with. The gateway worked out the usual
 *  kinds; any other gets one of its own name. */
export function folderFor(volume: string, d: AppDefaults | null, mediaRoot = '/srv/media'): string {
  return d?.folders.find((f) => f.key === volume)?.folder || `${mediaRoot.replace(/\/$/, '')}/${volume}`;
}

/** The app's folders whose disk can be picked: its data and its cache. */
export const movable = (app: CatalogueApp): { name: string; kind: string; of: string }[] => [
  ...app.volumes.filter((v) => v.kind === 'data' || v.kind === 'cache').map((v) => ({ name: v.name, kind: v.kind, of: '' })),
  ...(app.services ?? []).flatMap((s) => (s.volumes ?? []).filter((v) => v.kind === 'data' || v.kind === 'cache').map((v) => ({ name: v.name, kind: v.kind, of: s.name }))),
];

/** The disk each of them starts on. */
export function placesFor(app: CatalogueApp, d: AppDefaults | null): Record<string, string> {
  if (!d || d.places.length < 2) return {};
  return Object.fromEntries(movable(app).map((v) => [v.name, v.kind === 'data' ? d.data : d.cache]));
}

/** What a picker calls one of them: "Data", or "Data: files" when the app has several. */
export function placeLabel(app: CatalogueApp, v: { name: string; kind: string; of: string }): string {
  const kind = v.kind === 'data' ? 'Data' : 'Cache';
  return movable(app).filter((x) => x.kind === v.kind).length > 1 ? `${kind}: ${v.name}` : kind;
}

/** Where an app's own folders are, one line per place. */
export function ownFolders(app: CatalogueApp, o: AppOptions, appsDir: string): { dir: string; holds: string }[] {
  const by = new Map<string, Set<string>>();
  const words: Record<string, string> = { config: 'settings', data: 'data', cache: 'cache' };
  for (const v of [...app.volumes, ...(app.services ?? []).flatMap((s) => s.volumes ?? [])]) {
    if (!words[v.kind]) continue;
    const dir = `${o.places?.[v.name] || appsDir}/${app.id}`;
    by.set(dir, (by.get(dir) ?? new Set()).add(words[v.kind]));
  }
  return [...by].map(([dir, holds]) => ({ dir, holds: [...holds].join(' and ') }));
}
