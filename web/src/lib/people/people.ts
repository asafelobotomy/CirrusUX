// People: who has an account in the panel, and what each may do. The words
// and levels here match the gateway's (internal/people); it is the gateway
// that enforces them.

export type Role = 'viewer' | 'member' | 'admin' | 'owner';
export type Area = 'apps' | 'files' | 'code' | 'server' | 'terminal';
export type Perms = Record<Area, string>;
export interface PersonFolder { path: string; change: boolean }

export interface Person {
  id: string; name: string; role: Role;
  /** Only what differs from the role. */
  perms: Partial<Perms>;
  folders: PersonFolder[];
  tailscale: string; fromConfig: boolean;
  password: boolean; mustChange: boolean; twoStep: boolean;
  invited: string | null;
  off: boolean; locked: boolean;
  ends: string | null; created: string; lastSeen: string | null;
}

export interface Rules {
  tailscale: boolean; password: boolean;
  twoStep: 'everyone' | 'admins' | 'optional';
  where: 'home' | 'tailnet';
  wrong: '5min' | '1h' | 'lock';
  stayHours: number;
  askNew: boolean;
}

export interface Login { login: string; name?: string; at: string }
export type RolePerms = Record<Role, Perms>;

export interface PeopleInfo {
  people: Person[]; requests: Login[]; rules: Rules;
  /** What each role gives now, and what it gave before anyone changed it. */
  roles: RolePerms; starts: RolePerms;
  tailnet: Login[];
  /** The panel has an address of its own, where passwords work. */
  local: boolean;
  /** The home network password, which `panel-passwd` sets on the server. */
  shared: 'none' | 'on' | 'off';
  /** The panel is for its owner alone, for now. */
  onePerson?: boolean;
  /** Then: the one account that opens it, or '' while there is none. */
  owner?: string;
  /** Why the accounts can't be read or changed, or ''. */
  broken: string;
  auth: 'tailscale' | 'header';
}

/** What an owner sets about someone. Left out stays as it is. */
export interface PersonEdit {
  id?: string; name?: string; role?: Role; perms?: Partial<Perms>; folders?: PersonFolder[];
  tailscale?: string; off?: boolean; ends?: string; password?: string;
}

export type Tone = 'all' | 'part' | 'look' | 'none';
export interface Level { value: string; short: string; label: string; hint: string; tone: Tone }

export const AREAS: { id: Area; label: string; title: string; hint?: string; levels: Level[] }[] = [
  { id: 'apps', label: 'Apps', title: 'Apps and media', hint: 'What is installed now, and anything installed later.', levels: [
    { value: 'none', short: 'None', label: 'None', hint: 'The Apps pages are hidden', tone: 'none' },
    { value: 'open', short: 'Open', label: 'Open', hint: 'See the apps and open them', tone: 'part' },
    { value: 'use', short: 'Use', label: 'Start and stop', hint: 'Start, stop and restart them too', tone: 'part' },
    { value: 'all', short: 'All', label: 'Everything', hint: 'Install, update and remove apps', tone: 'all' },
  ] },
  { id: 'files', label: 'Files', title: 'Files and backups', levels: [
    { value: 'none', short: 'None', label: 'None', hint: 'The Files pages are hidden', tone: 'none' },
    { value: 'look', short: 'Look', label: 'Look', hint: 'See folders and backups, open nothing', tone: 'look' },
    { value: 'own', short: 'Own', label: 'Chosen folders', hint: 'Only the folders you pick', tone: 'part' },
    { value: 'all', short: 'All', label: 'Everything', hint: 'Every drive, and backups', tone: 'all' },
  ] },
  { id: 'code', label: 'Code', title: 'Repositories and builds', levels: [
    { value: 'none', short: 'None', label: 'None', hint: 'The Code pages are hidden', tone: 'none' },
    { value: 'look', short: 'Look', label: 'Look', hint: 'Read and clone every repository', tone: 'look' },
    { value: 'own', short: 'Own', label: 'Their own', hint: 'Make repositories, and change those', tone: 'part' },
    { value: 'all', short: 'All', label: 'Everything', hint: 'Every repository, and copies to GitHub', tone: 'all' },
  ] },
  { id: 'server', label: 'Server', title: 'Server, network and updates', levels: [
    { value: 'none', short: 'None', label: 'None', hint: 'The Server pages are hidden', tone: 'none' },
    { value: 'look', short: 'Look', label: 'Look', hint: 'See how the server is, change nothing', tone: 'look' },
    { value: 'all', short: 'All', label: 'Everything', hint: 'Updates, logs, accounts and network', tone: 'all' },
  ] },
  { id: 'terminal', label: 'Terminal', title: 'Terminal', hint: "It asks for a server account's own key or password as well.", levels: [
    { value: 'none', short: 'None', label: 'None', hint: 'The Terminal page is hidden', tone: 'none' },
    { value: 'allowed', short: 'Key', label: 'Allowed', hint: 'With a key or password of the server', tone: 'all' },
  ] },
];

export const ROLES: { id: Role; label: string; hint: string; long: string }[] = [
  { id: 'viewer', label: 'Viewer', hint: 'Looks around, changes nothing', long: 'Looks, changes nothing' },
  { id: 'member', label: 'Member', hint: 'Uses the server day to day', long: 'Uses apps, own files and code' },
  { id: 'admin', label: 'Admin', hint: 'Runs the server with you', long: 'Everything but people' },
  { id: 'owner', label: 'Owner', hint: 'Everything, people included', long: 'Everything' },
];

export const roleLabel = (r: Role): string => ROLES.find((x) => x.id === r)?.label ?? r;
export const areaOf = (id: Area) => AREAS.find((a) => a.id === id)!;
export const levelOf = (area: Area, value: string): Level => areaOf(area).levels.find((l) => l.value === value) ?? areaOf(area).levels[0];

/** An owner's levels. */
export const FULL: Perms = { apps: 'all', files: 'all', code: 'all', server: 'all', terminal: 'allowed' };

/** What the roles start with, until someone changes it. */
export const STARTS: RolePerms = {
  viewer: { apps: 'open', files: 'none', code: 'look', server: 'look', terminal: 'none' },
  member: { apps: 'use', files: 'own', code: 'own', server: 'look', terminal: 'none' },
  admin: { ...FULL },
  owner: { ...FULL },
};

/** Whether a level is at least another. One that isn't known never is. */
export function reaches(area: Area, has: string, wants: string): boolean {
  const order = areaOf(area).levels.map((l) => l.value);
  const want = order.indexOf(wants);
  return want > 0 && order.indexOf(has) >= want;
}

type Rowish = Pick<Person, 'role' | 'perms'>;

/** What someone has in an area: their own setting, or the role's. */
export const levelFor = (p: Rowish, area: Area, roles: RolePerms): string =>
  p.role === 'owner' ? FULL[area] : (p.perms[area] ?? roles[p.role][area]);

/** The areas where someone differs from their role. */
export const changedAreas = (p: Rowish, roles: RolePerms): Area[] =>
  p.role === 'owner' ? [] : AREAS.map((a) => a.id).filter((a) => p.perms[a] !== undefined && p.perms[a] !== roles[p.role][a]);

/** The settings with one box changed. What the role gives anyway isn't kept,
 *  so the person follows the role again. */
export function withLevel(p: Rowish, area: Area, level: string, roles: RolePerms): Partial<Perms> {
  const next = { ...p.perms };
  if (level === roles[p.role][area]) delete next[area];
  else next[area] = level;
  return next;
}

/** A sign-in name made from a name or a login. */
export function idFrom(s: string): string {
  const plain = s.split('@')[0].normalize('NFD').toLowerCase().replace(/[^a-z0-9-]/g, '');
  return plain.replace(/^[^a-z]+/, '').slice(0, 32);
}

const RESERVED = ['local', 'dev'];

/** Why a sign-in name can't be used, or ''. */
export function idProblem(id: string, taken: string[]): string {
  if (!id) return '';
  if (!/^[a-z][a-z0-9-]{0,31}$/.test(id)) return 'Start with a letter, then lower-case letters, digits and dashes.';
  if (RESERVED.includes(id)) return 'The panel uses that name itself.';
  return taken.includes(id) ? `There is already someone called ${id}.` : '';
}

/** Why a folder can't be given, or ''. */
export function folderProblem(path: string, have: PersonFolder[]): string {
  if (!path.startsWith('/') || path === '/' || path !== '/' + path.split('/').filter((x) => x && x !== '.' && x !== '..').join('/')) return 'Type the whole path, such as /mnt/media.';
  return have.some((f) => f.path === path) ? 'That folder is on the list already.' : '';
}

/** How good a password is: long beats complicated. */
export function strength(pw: string): { score: 0 | 1 | 2 | 3; word: string } {
  const n = [...pw].length;
  const variety = new Set(pw).size;
  if (n < 12) return { score: n ? 1 : 0, word: n ? 'Too short.' : '' };
  if (variety < 6) return { score: 1, word: 'Too easy to guess.' };
  return n >= 18 || (n >= 14 && variety >= 10) ? { score: 3, word: 'Strong.' } : { score: 2, word: 'Good.' };
}

/** Everyone who signs in some way, as "Alice, Sam and 2 others". */
export function names(list: { name: string; id: string }[], none = 'Nobody yet'): string {
  const n = list.map((p) => p.name || p.id);
  if (!n.length) return none;
  if (n.length === 1) return n[0];
  if (n.length <= 3) return `${n.slice(0, -1).join(', ')} and ${n[n.length - 1]}`;
  return `${n.slice(0, 2).join(', ')} and ${n.length - 2} others`;
}

/** What to say about how a person stands, beside their name. */
export function standing(p: Person, now: Date): { text: string; tone: 'muted' | 'warn' | 'bad' } | null {
  if (p.off) return { text: 'Switched off', tone: 'bad' };
  if (p.ends && new Date(p.ends) <= now) return { text: 'Ended', tone: 'bad' };
  if (p.locked) return { text: 'Locked', tone: 'bad' };
  if (p.invited && !p.password) return { text: 'Invited', tone: 'muted' };
  if (!p.tailscale && !p.password) return { text: 'No way to sign in', tone: 'warn' };
  if (p.mustChange) return { text: 'Temporary password', tone: 'muted' };
  return null;
}

/** Whether the rules are as strong as this panel makes them. */
export const strongRules = (r: Rules, shared: boolean, local = true): boolean =>
  !local || !shared && (!r.password || (r.twoStep !== 'optional'));

/** On a panel for one person, the accounts that open nothing: left over from a version that let several in. */
export const leftOver = (info: Pick<PeopleInfo, 'people' | 'owner'>): Person[] => (info.owner ? info.people.filter((p) => p.id !== info.owner) : []);

/** The people of the tailnet who have no account. */
export const strangers = (info: Pick<PeopleInfo, 'people' | 'tailnet' | 'requests'>): Login[] =>
  info.tailnet.filter((t) => !info.people.some((p) => p.tailscale === t.login) && !info.requests.some((r) => r.login === t.login));

/** Someone about to be added: what they get, and how they will sign in. */
export interface Draft {
  name: string; id: string; role: Role; perms: Partial<Perms>; folders: PersonFolder[];
  /** Their login, when they sign in with Tailscale. */
  tailscale: string; useTailscale: boolean;
  usePassword: boolean; how: 'link' | 'temporary'; password: string;
  /** A date such as 2027-01-31, or ''. */
  ends: string;
}

export const newDraft = (from?: Login): Draft => ({
  name: from?.name ?? '', id: idFrom(from?.name || from?.login || ''), role: 'viewer', perms: {}, folders: [],
  tailscale: from?.login ?? '', useTailscale: !!from, usePassword: false, how: 'link', password: '', ends: '',
});

/** What is still missing before a draft can become an account, or ''. */
export function draftProblem(d: Draft, taken: string[]): string {
  if (!d.id) return 'Give them a sign-in name.';
  const id = idProblem(d.id, taken);
  if (id) return id;
  if (d.useTailscale && !/^\S+$/.test(d.tailscale)) return 'Pick their Tailscale login.';
  if (d.usePassword && d.how === 'temporary' && strength(d.password).score < 2) return 'Give them a temporary password of at least 12 characters.';
  return d.useTailscale || d.usePassword ? '' : 'Pick at least one way for them to sign in.';
}

/** The account a draft asks for. A link is made after it. */
export const draftEdit = (d: Draft): PersonEdit => ({
  id: d.id, name: d.name.trim() || d.id, role: d.role, perms: d.role === 'owner' ? {} : d.perms, folders: d.folders,
  tailscale: d.useTailscale ? d.tailscale.trim().toLowerCase() : '', ends: d.role === 'owner' ? '' : d.ends,
  ...(d.usePassword && d.how === 'temporary' ? { password: d.password } : {}),
});
