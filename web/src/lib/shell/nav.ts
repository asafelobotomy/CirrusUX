// Every page, in groups: what the sidebar, the phone's menu and the command
// palette list. A page that doesn't suit this server isn't shown.
import type { Component } from 'svelte';
import * as I from '../icons';
import type { Route } from '../state/ui.svelte';
import { can, has, isOwner, mode } from '../api.svelte';

export interface NavItem {
  route: Route;
  label: string;
  icon: Component;
  available?: () => boolean;
  /** Shown indented, under the item before it. */
  sub?: boolean;
}

export interface NavGroup { title: string; items: NavItem[] }

/** The drives as a whole, not only a person's own folders. */
const seesFiles = (): boolean => can('files', 'look') && mode.may.files !== 'own';

const HOME: NavItem = { route: 'home', label: 'Home', icon: I.House };

export const NAV: NavGroup[] = [
  { title: '', items: [HOME, { route: 'chat', label: 'Chat', icon: I.MessageCircle }] },
  {
    title: 'Apps',
    items: [
      { route: 'installed', label: 'Installed', icon: I.Package, available: () => can('apps', 'open') },
      { route: 'apps', label: 'CirrusStore', icon: I.Store, available: () => has('apps') && can('apps', 'open') },
    ],
  },
  {
    title: 'Data',
    items: [
      { route: 'backups', label: 'Backups', icon: I.Archive, available: () => has('backup') && seesFiles() },
      { route: 'storage', label: 'Storage', icon: I.HardDrive, available: () => has('storage') && seesFiles() },
      { route: 'file-manager', label: 'File manager', icon: I.Folder, available: () => has('files') && can('files', 'look'), sub: true },
      { route: 'files', label: 'File transfer', icon: I.ArrowLeftRight, available: () => has('access') && seesFiles() },
    ],
  },
  {
    title: 'Code',
    items: [
      { route: 'git', label: 'Repositories', icon: I.GitBranch, available: () => mode.git && can('code', 'look') },
      { route: 'builds', label: 'Builds', icon: I.Hammer, available: () => mode.git && can('code', 'look') },
    ],
  },
  {
    title: 'Server',
    items: [
      { route: 'resources', label: 'Resources', icon: I.Gauge, available: () => can('server', 'look') },
      { route: 'security', label: 'Security', icon: I.ShieldCheck, available: () => (has('security') || has('av') || has('egress')) && can('server', 'look') },
      { route: 'vault', label: 'Vault', icon: I.Vault, available: isOwner },
      { route: 'people', label: 'People', icon: I.Users, available: isOwner },
      { route: 'accounts', label: 'Accounts', icon: I.UserLock, available: () => has('access') && can('server', 'look') },
      { route: 'network', label: 'Network', icon: I.Network, available: () => can('server', 'look') },
      { route: 'terminal', label: 'Terminal', icon: I.SquareTerminal, available: () => mode.terminal && can('terminal', 'allowed') },
      { route: 'updates', label: 'Updates', icon: I.RefreshCw, available: () => can('apps', 'open') || can('server', 'look') },
      { route: 'logs', label: 'Logs', icon: I.ScrollText, available: () => can('server', 'all') },
    ],
  },
  {
    title: 'Panel',
    items: [
      { route: 'notices', label: 'Notices', icon: I.Bell, available: isOwner },
      { route: 'activity', label: 'Activity', icon: I.History },
      { route: 'settings', label: 'Settings', icon: I.Settings },
    ],
  },
];

/** Pages reached from another page: the breadcrumbs name their parent. */
const INNER: (NavItem & { parent: Route })[] = [
  { route: 'git-profile', label: 'Your Git profile', icon: I.User, parent: 'git', available: () => mode.git && can('code', 'look') },
  { route: 'models', label: 'Models', icon: I.Cpu, parent: 'settings', available: isOwner },
  { route: 'command-line', label: 'Command line', icon: I.SquareTerminal, parent: 'settings', available: isOwner },
  { route: 'connected-apps', label: 'Connected apps', icon: I.Plug, parent: 'settings', available: isOwner },
  { route: 'my-sign-in', label: 'Your sign-in', icon: I.KeyRound, parent: 'settings' },
  { route: 'theme-editor', label: 'Theme editor', icon: I.Palette, parent: 'settings' },
  { route: 'gallery', label: 'Components', icon: I.Component, parent: 'settings' },
];

/** Whether a page suits this server. */
export const shown = (n: NavItem): boolean => n.available?.() ?? true;

export const ALL_NAV: NavItem[] = [...NAV.flatMap((g) => g.items), ...INNER];

/** The groups with the pages this server has. */
export const visibleNav = (): NavGroup[] =>
  NAV.map((g) => ({ ...g, items: g.items.filter(shown) })).filter((g) => g.items.length);

export interface Crumb { label: string; href?: string }

/** The group, the page and whatever is open in it. */
export function crumbs(route: Route, inside: Crumb[] = []): Crumb[] {
  const inner = INNER.find((n) => n.route === route);
  const base = inner ? inner.parent : route;
  const group = NAV.find((g) => g.items.some((n) => n.route === base));
  const page = group?.items.find((n) => n.route === base);
  const out: Crumb[] = [];
  if (group?.title && group.title !== 'Panel') out.push({ label: group.title });
  const over = page?.sub ? group!.items[group!.items.indexOf(page) - 1] : null;
  if (over && shown(over)) out.push({ label: over.label, href: `#/${over.route}` });
  if (page) out.push({ label: page.label, href: `#/${page.route}` });
  if (inner) out.push({ label: inner.label, href: `#/${inner.route}` });
  return [...out, ...inside];
}

/** The browser tab's name for a page: what is open in it, the page, the server. */
export function pageTitle(route: Route, server: string, open: Crumb[] = []): string {
  const page = ALL_NAV.find((n) => n.route === route)?.label ?? 'Page not found';
  return [open.at(-1)?.label, page, server, 'CirrusUX'].filter(Boolean).join(' · ');
}

/** Which menu entry is lit for a route. */
export const navRoute = (route: Route): Route => INNER.find((n) => n.route === route)?.parent ?? route;
