// The People page's view of the gateway. In demo mode changes are kept in
// the page only.
import { api, mode } from '../api.svelte';
import * as demo from '../demo/people';
import type { PeopleInfo, Perms, Person, PersonEdit, Role, RolePerms, Rules } from './people';

const send = <T>(method: string, path: string, body?: unknown): Promise<T> =>
  api<T>(path, { method, body: body === undefined ? undefined : JSON.stringify(body) });
const at = (id: string): string => '/api/people/' + encodeURIComponent(id);

export const loadPeople = (): Promise<PeopleInfo> => (mode.live ? api('/api/people') : demo.load());
export const addPerson = (e: PersonEdit): Promise<Person> => (mode.live ? send('POST', '/api/people', e) : demo.add(e));
export const putPerson = (id: string, e: PersonEdit): Promise<Person> => (mode.live ? send('PUT', at(id), e) : demo.put(id, e));
export const removePerson = (id: string): Promise<void> => (mode.live ? send('DELETE', at(id)) : demo.remove(id));
export async function invite(id: string): Promise<{ url: string; expires: string }> {
  const r = mode.live ? await send<{ path: string; base: string; expires: string }>('POST', at(id) + '/invite') : demo.invite(id);
  return { url: r.base + r.path, expires: r.expires };
}
/** Unlocks someone, and turns off codes whose app they lost. */
export const resetPerson = (id: string, twoStep: boolean): Promise<Person> => (mode.live ? send('POST', at(id) + '/reset', { twoStep }) : demo.reset(id, twoStep));
export const putRules = (r: Rules): Promise<Rules> => (mode.live ? send('PUT', '/api/people/rules', r) : demo.putRules(r));
export const putRoles = (r: Partial<Record<Role, Perms>>): Promise<RolePerms> => (mode.live ? send('PUT', '/api/people/roles', r) : demo.putRoles(r));
export const putShared = (on: boolean): Promise<void> => (mode.live ? send('PUT', '/api/people/shared', { on }) : demo.putShared(on));
export const dropRequest = (login: string): Promise<void> => (mode.live ? send('DELETE', '/api/people/requests/' + encodeURIComponent(login)) : demo.dropRequest(login));

// ---- a person's own sign-in ----

export interface MySignIn {
  /** False for the home network password, which has nothing of its own. */
  account: boolean;
  /** Signed in with the home network password, and there is no account yet to be the owner's. */
  canMake: boolean;
  password: boolean; twoStep: boolean; recoveryLeft: number; tailscale: string;
  /** The rules ask this person for a code. */
  needsCode: boolean;
  /** Passwords can be used here at all. */
  passwords: boolean;
}

export const mySignIn = (): Promise<MySignIn> => (mode.live ? api('/api/me/signin') : demo.mySignIn());
/** Makes the owner's own account. `next` is where to go on signing in with it. */
export const makeMine = (a: { id: string; name: string; password: string; tailscale: string }): Promise<{ next: string }> => send('POST', '/api/me/account', a);
export const myPassword = (current: string, next: string): Promise<void> => (mode.live ? send('PUT', '/api/me/password', { current, new: next }) : demo.myPassword());
export const startCodes = (): Promise<{ secret: string; qr: string }> => (mode.live ? send('POST', '/api/me/totp') : demo.startCodes());
export const turnOnCodes = (secret: string, code: string, password: string): Promise<{ codes: string[] }> =>
  mode.live ? send('PUT', '/api/me/totp', { secret, code, password }) : demo.turnOnCodes(code);
export const turnOffCodes = (code: string): Promise<void> => (mode.live ? send('DELETE', '/api/me/totp', { code }) : demo.turnOffCodes());
export const newRecovery = (code: string): Promise<{ codes: string[] }> => (mode.live ? send('POST', '/api/me/recovery', { code }) : demo.newRecovery());
export const signOutElsewhere = (): Promise<void> => (mode.live ? send('POST', '/api/me/signout') : Promise.resolve());
