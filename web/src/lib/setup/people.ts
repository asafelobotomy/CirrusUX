// The People step's unfinished work: accounts to make or change, kept until
// the last step (setupPeople in internal/gateway/setup_people.go).
import type { Draft, Person, PersonEdit, RolePerms, Rules } from '../people/people';
import type { Line } from './plan';

export interface PeopleDraft {
  add: Draft[];
  edit: Record<string, PersonEdit>;
  rules: Rules | null;
  starts: RolePerms | null;
}

export const noPeople = (): PeopleDraft => ({ add: [], edit: {}, rules: null, starts: null });

export const peopleChanged = (d: PeopleDraft): boolean => !!(d.add.length || Object.keys(d.edit).length || d.rules || d.starts);

/** The draft as it may be stored: never with a password in it. Someone who
 *  was to get a temporary one gets a link instead, unless it's typed again. */
export function withoutPasswords(d: PeopleDraft): PeopleDraft {
  const add = d.add.map((p) => (p.password ? { ...p, password: '', how: 'link' as const } : p));
  const edit = Object.fromEntries(Object.entries(d.edit).map(([id, { password: _, ...rest }]) => [id, rest]));
  return { ...d, add, edit };
}

/** A stored draft, or an empty one when it isn't usable. */
export function readPeople(x: unknown): PeopleDraft {
  const d = x as Partial<PeopleDraft> | null | undefined;
  if (!d || typeof d !== 'object' || !Array.isArray(d.add) || !d.add.every((p) => p && typeof p.id === 'string')) return noPeople();
  return { add: d.add, edit: d.edit && typeof d.edit === 'object' ? d.edit : {}, rules: d.rules ?? null, starts: d.starts ?? null };
}

/** Someone about to be added, as a row of the table. */
export function asPerson(d: Draft, soon: string): Person {
  return {
    id: d.id, name: d.name.trim() || d.id, role: d.role, perms: d.perms, folders: d.folders, tailscale: d.useTailscale ? d.tailscale : '', fromConfig: false,
    password: d.usePassword && d.how === 'temporary', mustChange: d.how === 'temporary', twoStep: false, invited: d.usePassword && d.how === 'link' ? soon : null,
    off: false, locked: false, ends: d.ends ? `${d.ends}T23:59:59Z` : null, created: soon, lastSeen: null,
  };
}

/** Everyone as they will be: the accounts there are with their changes, then the new ones. */
export const asPlanned = (people: Person[], d: PeopleDraft, soon: string): Person[] => [
  ...people.map((p) => { const { ends: _, password: __, ...e } = d.edit[p.id] ?? {}; return { ...p, ...e } as Person; }),
  ...d.add.map((x) => asPerson(x, soon)),
];

/** Adds a change to someone's edit; one that puts everything back is dropped. */
export function withEdit(d: PeopleDraft, was: Person, e: PersonEdit): PeopleDraft {
  const all = { ...d.edit[was.id], ...e };
  const left = Object.fromEntries(Object.entries(all).filter(([k, v]) => JSON.stringify(v) !== JSON.stringify(was[k as keyof Person])));
  const { [was.id]: _, ...others } = d.edit;
  return { ...d, edit: Object.keys(left).length ? { ...others, [was.id]: left } : others };
}

const ROLE = { viewer: 'a Viewer', member: 'a Member', admin: 'an Admin', owner: 'an Owner' };

/** The People group of the Review step. */
export function peopleLines(d: PeopleDraft, listed: (items: string[]) => string): Line[] {
  const out: Line[] = [];
  const say = (text: string) => out.push({ text, change: true });
  if (d.add.length) say(`Make ${d.add.length === 1 ? 'an account' : 'accounts'} for ${listed(d.add.map((p) => `${p.name.trim() || p.id} (${ROLE[p.role]})`))}`);
  const owners = d.add.filter((p) => p.role === 'owner').map((p) => p.name.trim() || p.id);
  if (owners.length) out.push({ text: `${listed(owners)} can then do everything you can, managing people included`, change: false });
  const edits = Object.entries(d.edit);
  if (edits.length) say(`Change what ${listed(edits.map(([id]) => id))} may do`);
  if (d.rules) say(`Change the sign-in rules${d.rules.twoStep === 'optional' ? ': a code after a password is optional' : ''}`);
  if (d.starts) say('Change what the roles start with');
  if (!out.length) out.push({ text: 'Nobody is added, and the sign-in rules stay as they are', change: false });
  return out;
}
