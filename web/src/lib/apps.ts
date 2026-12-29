// The app launcher's tiles (PLAN §4.3). Apps the app store installed come
// from its own records: name, port, scheme, icon and colour, no guessing.
// Any other container that publishes a port gets a tile too, named and
// coloured from a small list of well-known apps.

export interface AppTile {
  /** The container's name. */
  id: string;
  name: string;
  port: number;
  https: boolean;
  icon: string;
  color: string;
  group: string;
  /** Its HTTPS address on the tailnet. */
  url?: string;
  /** Its port is open to the server itself only. */
  local?: boolean;
}

/** Where a browser opens an app: its HTTPS address if it has one, else its
 *  port. Empty when only the server itself can reach it. */
export function addressOf(a: Pick<AppTile, 'https' | 'port' | 'url' | 'local'>, host: string): string {
  if (a.url) return `${a.url}/`;
  return a.local ? '' : `${a.https ? 'https' : 'http'}://${host}:${a.port}/`;
}

/** The host apps open on. On the local address of a single machine that is
 *  the one the panel itself was opened on: a server's name often doesn't
 *  resolve on a home network, and the address someone typed does. A host
 *  that was set (CIRRUS_SERVER_HOST), a split setup and a tunnel keep theirs. */
export function appHost(m: { live: boolean; local: boolean; setup: string; server: string; serverHost: string }, here: string): string {
  const loopback = !here || here === 'localhost' || here.endsWith('.localhost') || here.startsWith('127.') || here === '[::1]';
  return m.live && m.local && m.setup === 'single' && m.serverHost === m.server && !loopback ? here : m.serverHost;
}

interface Known { name: string; icon: string; color: string; group: string; https?: boolean }

/** Well-known apps by their base container name. */
const KNOWN: Record<string, Known> = {
  jellyfin: { name: 'Jellyfin', icon: 'Clapperboard', color: '#a35ee8', group: 'Watch & listen' },
  plex: { name: 'Plex', icon: 'Clapperboard', color: '#e5a00d', group: 'Watch & listen' },
  emby: { name: 'Emby', icon: 'Clapperboard', color: '#52b54b', group: 'Watch & listen' },
  navidrome: { name: 'Navidrome', icon: 'Music', color: '#3fa7ff', group: 'Watch & listen' },
  audiobookshelf: { name: 'Audiobookshelf', icon: 'Headphones', color: '#e9a23b', group: 'Watch & listen' },
  kavita: { name: 'Kavita', icon: 'BookOpen', color: '#4cc38a', group: 'Watch & listen' },
  tinymediamanager: { name: 'tinyMediaManager', icon: 'Film', color: '#e56b6f', group: 'Manage' },
  'musicbrainz-picard': { name: 'Picard', icon: 'Tags', color: '#8d7cf6', group: 'Manage', https: true },
  picard: { name: 'Picard', icon: 'Tags', color: '#8d7cf6', group: 'Manage', https: true },
  nextcloud: { name: 'Nextcloud', icon: 'Cloud', color: '#0082c9', group: 'Files' },
  immich: { name: 'Immich', icon: 'Image', color: '#4250af', group: 'Files' },
  syncthing: { name: 'Syncthing', icon: 'RefreshCw', color: '#0891d1', group: 'Files' },
  'home-assistant': { name: 'Home Assistant', icon: 'House', color: '#18bcf2', group: 'Home' },
  homeassistant: { name: 'Home Assistant', icon: 'House', color: '#18bcf2', group: 'Home' },
  vaultwarden: { name: 'Vaultwarden', icon: 'Lock', color: '#175ddc', group: 'Home' },
};

const PALETTE = ['#5b8def', '#4cc38a', '#e9a23b', '#a35ee8', '#e56b6f', '#3fa7ff', '#8d7cf6'];

/** "jellyfin-1" (a compose replica) → "jellyfin"; 1Panel's "1Panel-jellyfin-a1B2" too. */
export function baseName(container: string): string {
  let base = container;
  if (/^1Panel-/i.test(base)) base = base.slice('1Panel-'.length).replace(/-[A-Za-z0-9]{4}$/, '');
  return base.replace(/-\d+$/, '').toLowerCase();
}

/** "jellyfin-1" → "Jellyfin"; unknown names are capitalised. */
export function appName(container: string): string {
  const base = baseName(container);
  return KNOWN[base]?.name ?? base.charAt(0).toUpperCase() + base.slice(1);
}

/** The installed app a container belongs to: "immich.database" is Immich's.
 *  An app's id has no dot. */
export function ownerOf<T extends { id: string }>(container: string, installed: T[]): T | undefined {
  const dot = container.indexOf('.');
  return dot > 0 ? installed.find((a) => a.id === container.slice(0, dot)) : undefined;
}

/** A container's name for people, with its app's. */
export function containerLabel(container: string, installed: { id: string; name: string }[]): string {
  const own = installed.find((x) => x.id === container);
  if (own) return own.name;
  const a = ownerOf(container, installed);
  return a ? `${a.name}: ${container.slice(a.id.length + 1)}` : appName(container);
}

/** The command that starts, stops or restarts a container, as the server
 *  runs it: with Podman an app is a service of systemd's. */
export function containerCommand(verb: string, container: string, runtime: string | undefined, installed: { id: string; runtime: string }[]): string {
  if (runtime !== 'podman') return `docker ${verb} ${container}`;
  const app = installed.some((a) => a.runtime === 'podman' && (a.id === container || container.startsWith(`${a.id}.`)));
  return app ? `systemctl ${verb} cirrusux-${container}` : `podman ${verb} ${container}`;
}

function hash(s: string): number {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return h;
}

/** Tiles for installed apps and other containers that publish a port, by name. */
export function tilesFor(
  containers: { name: string; port: number | null }[],
  installed: { id: string; name: string; mainPort: number; https?: boolean; url?: string; options?: { local?: boolean } }[] = [],
  catalogue: { id: string; icon: string; color: string; group: string }[] = [],
): AppTile[] {
  const fromStore: AppTile[] = installed.map((a) => {
    const c = catalogue.find((x) => x.id === a.id);
    const k = KNOWN[a.id];
    return {
      id: a.id, name: a.name, port: a.mainPort, https: !!a.https, url: a.url, local: a.options?.local,
      icon: c?.icon ?? k?.icon ?? 'Package', color: c?.color ?? k?.color ?? PALETTE[hash(a.id) % PALETTE.length],
      group: c?.group ?? k?.group ?? 'Apps',
    };
  });
  const others = containers
    .filter((c) => c.port && !installed.some((a) => a.id === c.name) && !ownerOf(c.name, installed))
    .map((c) => {
      const k = KNOWN[baseName(c.name)];
      return {
        id: c.name,
        name: appName(c.name),
        port: c.port!,
        https: k?.https ?? false,
        icon: k?.icon ?? 'Package',
        color: k?.color ?? PALETTE[hash(c.name) % PALETTE.length],
        group: k?.group ?? 'Apps',
      };
    });
  return [...fromStore, ...others].sort((a, b) => a.name.localeCompare(b.name));
}
