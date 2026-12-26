// The People step's unfinished work: accounts to make or change, kept until
// the last step (setupPeople in internal/gateway/setup_people.go).

export interface Folder { path: string; change: boolean }
export type Perms = Record<string, string>;

/** What an owner sets about someone (gateway.PersonEdit). */
export interface PersonEdit {
  id?: string; name?: string; role?: string; perms?: Perms; folders?: Folder[]; tailscale?: string; off?: boolean; ends?: string; password?: string;
}

export interface Rules { tailscale: boolean; password: boolean; twoStep: string; where: string; wrong: string; stayHours: number; askNew: boolean }

export interface PeopleDraft { add: PersonEdit[]; edit: Record<string, PersonEdit>; rules: Rules | null; starts: Record<string, Perms> | null }

export const noPeople = (): PeopleDraft => ({ add: [], edit: {}, rules: null, starts: null });

export const peopleChanged = (d: PeopleDraft): boolean => !!(d.add.length || Object.keys(d.edit).length || d.rules || d.starts);

/** The draft as it may be stored: never with a password in it. */
export function withoutPasswords(d: PeopleDraft): PeopleDraft {
  const clean = ({ password: _, ...rest }: PersonEdit): PersonEdit => rest;
  return { ...d, add: d.add.map(clean), edit: Object.fromEntries(Object.entries(d.edit).map(([id, e]) => [id, clean(e)])) };
}

/** A stored draft, or an empty one when it isn't usable. */
export function readPeople(x: unknown): PeopleDraft {
  const d = x as Partial<PeopleDraft> | null | undefined;
  if (!d || typeof d !== 'object' || !Array.isArray(d.add) || typeof d.edit !== 'object') return noPeople();
  return { add: d.add, edit: d.edit ?? {}, rules: d.rules ?? null, starts: d.starts ?? null };
}
