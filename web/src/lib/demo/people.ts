// Sample people for demo mode, and changes that last until a reload.
import { ApiError, mode } from '../api.svelte';
import { now } from '../time.svelte';
import { STARTS, type PeopleInfo, type Perms, type Person, type PersonEdit, type Role, type RolePerms, type Rules } from '../people/people';
import type { MySignIn } from '../people/api';

const ago = (days: number) => new Date(now().getTime() - days * 86_400_000).toISOString();
const person = (p: Partial<Person> & Pick<Person, 'id' | 'name' | 'role'>): Person => ({
  perms: {}, folders: [], tailscale: '', fromConfig: false, password: false, mustChange: false, twoStep: false,
  invited: null, off: false, locked: false, ends: null, created: ago(40), lastSeen: null, ...p,
});

const info: PeopleInfo = {
  people: [
    person({ id: 'alice', name: 'Alice', role: 'owner', tailscale: 'alice@example.com', fromConfig: true, lastSeen: ago(0) }),
    person({ id: 'sam', name: 'Sam', role: 'member', perms: { files: 'all' }, tailscale: 'sam@example.com', password: true, twoStep: true, lastSeen: ago(1) }),
    person({ id: 'morgan', name: 'Morgan', role: 'viewer', perms: { files: 'own' }, folders: [{ path: '/mnt/media', change: false }], invited: ago(-1.5), created: ago(0.5) }),
  ],
  requests: [{ login: 'kim@example.com', name: 'Kim', at: ago(0.1) }],
  rules: { tailscale: true, password: true, twoStep: 'everyone', where: 'tailnet', wrong: '5min', stayHours: 168, askNew: true },
  roles: structuredClone(STARTS), starts: structuredClone(STARTS),
  tailnet: [{ login: 'alice@example.com', name: 'Alice', at: '' }, { login: 'sam@example.com', name: 'Sam', at: '' }, { login: 'robin@example.com', name: 'Robin', at: '' }],
  local: true, shared: 'off', broken: '', auth: 'tailscale',
};

const find = (id: string): Person => {
  const p = info.people.find((x) => x.id === id);
  if (!p) throw new ApiError(404, "There's no such person");
  return p;
};
const copy = <T>(v: T): T => structuredClone(v);

/** The gateway refuses to be left without an owner, and so does this. */
function keepOwner(change: () => void): void {
  const before = copy(info.people);
  change();
  if (!info.people.some((p) => p.role === 'owner' && !p.off && (p.tailscale || p.password))) {
    info.people = before;
    throw new ApiError(409, 'Nobody could sign in as the owner any more. Set up another way to sign in first, and check that it works');
  }
}

function apply(p: Person, e: PersonEdit): void {
  const { password, ends, ...rest } = e;
  Object.assign(p, copy(rest));
  if (ends !== undefined) p.ends = ends ? new Date(ends + 'T23:59:59').toISOString() : null;
  if (password) Object.assign(p, { password: true, mustChange: true, invited: null });
}

export async function load(): Promise<PeopleInfo> {
  // The panel is for its owner alone, for now. The others are kept to show
  // the page for several people, when that is switched on again.
  return mode.onePerson ? { ...copy(info), onePerson: true, owner: 'alice', people: copy(info.people.filter((p) => p.role === 'owner')), requests: [] } : copy(info);
}
export async function add(e: PersonEdit): Promise<Person> {
  const p = person({ id: e.id!, name: e.name ?? '', role: e.role ?? 'member', created: ago(0) });
  apply(p, e);
  info.people.push(p);
  info.requests = info.requests.filter((r) => r.login !== p.tailscale);
  return copy(p);
}
export async function put(id: string, e: PersonEdit): Promise<Person> {
  keepOwner(() => apply(find(id), e));
  return copy(find(id));
}
export async function remove(id: string): Promise<void> {
  keepOwner(() => (info.people = info.people.filter((p) => p.id !== id)));
}
export function invite(id: string): { path: string; base: string; expires: string } {
  find(id).invited = ago(-2);
  return { base: 'https://192.0.2.10:8443', path: '/join/sample-link-that-opens-nothing', expires: ago(-2) };
}
export async function reset(id: string, twoStep: boolean): Promise<Person> {
  Object.assign(find(id), { locked: false }, twoStep ? { twoStep: false } : {});
  return copy(find(id));
}
export async function putRules(r: Rules): Promise<Rules> { info.rules = copy(r); return copy(r); }
export async function putRoles(r: Partial<Record<Role, Perms>>): Promise<RolePerms> { Object.assign(info.roles, copy(r)); return copy(info.roles); }
export async function putShared(on: boolean): Promise<void> { info.shared = on ? 'on' : 'off'; }
export async function dropRequest(login: string): Promise<void> { info.requests = info.requests.filter((r) => r.login !== login); }

const me: MySignIn = { account: true, canMake: false, password: false, twoStep: false, recoveryLeft: 0, tailscale: 'alice@example.com', needsCode: true, passwords: true };
const CODES = ['7kq2-m4xp-c3vt', 'p9d3-vw8n-h7ru', 'h2r6-ty5c-k8mb', 'x4b8-jn3s-w6qe', 'q6m7-zc7f-d2ha', 'w3t9-kd2h-n5gy', 'n8v5-rg4b-s9jp', 'e4y7-ps6m-u3xc'];
const QR = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 33 33"><path fill="#fff" d="M0 0h33v33H0z"/><text x="16.5" y="18" font-size="4" text-anchor="middle" font-family="sans-serif">Sample</text></svg>';
export async function mySignIn(): Promise<MySignIn> { return copy(me); }
export async function myPassword(): Promise<void> { me.password = true; }
export async function startCodes(): Promise<{ secret: string; qr: string }> { return { secret: 'JBSWY3DPEHPK3PXP4QT2M7RAJBSWY3DP', qr: QR }; }
export async function turnOnCodes(code: string): Promise<{ codes: string[] }> {
  if (!/^\d{6}$/.test(code)) throw new ApiError(403, "That code isn't right. Type the one the app shows now.");
  Object.assign(me, { twoStep: true, recoveryLeft: 8 });
  return { codes: CODES };
}
export async function turnOffCodes(): Promise<void> { Object.assign(me, { twoStep: false, recoveryLeft: 0 }); }
export async function newRecovery(): Promise<{ codes: string[] }> { me.recoveryLeft = 8; return { codes: CODES }; }
