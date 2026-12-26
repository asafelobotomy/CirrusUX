// Every page, in groups: what the sidebar, the phone's menu and the command
// palette list. A page that doesn't suit this server isn't shown.
import type { Component } from 'svelte';
import * as I from '../icons';
import type { Route } from '../state/ui.svelte';
import { has, mode } from '../api.svelte';

export interface NavItem {
  route: Route;
  label: string;
  icon: Component;
  available?: () => boolean;
  /** Shown indented, under the item before it. */
  sub?: boolean;
}

export interface NavGroup { title: string; items: NavItem[] }

const HOME: NavItem = { route: 'home', label: 'Home', icon: I.House };

export const NAV: NavGroup[] = [
  { title: '', items: [HOME] },
  {
    title: 'Apps',
    items: [
      { route: 'installed', label: 'Installed', icon: I.Package },
      { route: 'apps', label: 'CirrusStore', icon: I.Store, available: () => has('apps') },
    ],
  },
  {
    title: 'Data',
    items: [
      { route: 'backups', label: 'Backups', icon: I.Archive, available: () => has('backup') },
      { route: 'storage', label: 'Storage', icon: I.HardDrive, available: () => has('storage') },
      { route: 'file-manager', label: 'File manager', icon: I.Folder, available: () => has('storage') || has('files'), sub: true },
      { route: 'files', label: 'File transfer', icon: I.ArrowLeftRight, available: () => has('access') },
    ],
  },
  {
    title: 'Code',
    items: [
      { route: 'git', label: 'Repositories', icon: I.GitBranch, available: () => mode.git },
      { route: 'builds', label: 'Builds', icon: I.Hammer, available: () => mode.git },
    ],
  },
  {
    title: 'Server',
    items: [
      { route: 'security', label: 'Security', icon: I.ShieldCheck, available: () => has('security') || has('av') || has('egress') },
      { route: 'accounts', label: 'Accounts', icon: I.Users, available: () => has('access') },
      { route: 'network', label: 'Network', icon: I.Network },
      { route: 'terminal', label: 'Terminal', icon: I.SquareTerminal, available: () => mode.terminal },
      { route: 'updates', label: 'Updates', icon: I.RefreshCw },
      { route: 'logs', label: 'Logs', icon: I.ScrollText },
    ],
  },
  {
    title: 'Panel',
    items: [
      { route: 'activity', label: 'Activity', icon: I.History },
      { route: 'settings', label: 'Settings', icon: I.Settings },
    ],
  },
];

/** Pages reached from another page: the breadcrumbs name their parent. */
const INNER: (NavItem & { parent: Route })[] = [
  { route: 'git-profile', label: 'Your Git profile', icon: I.User, parent: 'git', available: () => mode.git },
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
  if (page) out.push({ label: page.label, href: `#/${page.route}` });
  if (inner) out.push({ label: inner.label, href: `#/${inner.route}` });
  return [...out, ...inside];
}

/** Which menu entry is lit for a route. */
export const navRoute = (route: Route): Route => INNER.find((n) => n.route === route)?.parent ?? route;
