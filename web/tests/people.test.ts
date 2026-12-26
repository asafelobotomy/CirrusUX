import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { changedAreas, folderProblem, idFrom, idProblem, leftOver, levelFor, names, reaches, standing, STARTS, strangers, strength, strongRules, withLevel, type Person, type Rules } from '../src/lib/people/people.ts';

const person = (p: Partial<Person>): Person => ({
  id: 'sam', name: 'Sam', role: 'member', perms: {}, folders: [], tailscale: '', fromConfig: false, password: false, mustChange: false,
  twoStep: false, invited: null, off: false, locked: false, ends: null, created: '', lastSeen: null, ...p,
});

describe('levels', () => {
  it('reaches a level and those below it, never an unknown one', () => {
    assert.equal(reaches('apps', 'use', 'open'), true);
    assert.equal(reaches('apps', 'open', 'use'), false);
    assert.equal(reaches('apps', 'all', 'none'), false);
    assert.equal(reaches('apps', 'root', 'open'), false);
    assert.equal(reaches('apps', 'all', 'root'), false);
  });
  it('follows the role until a box is changed, and again when it is changed back', () => {
    const p = person({});
    assert.equal(levelFor(p, 'files', STARTS), 'own');
    p.perms = withLevel(p, 'files', 'all', STARTS);
    assert.deepEqual(p.perms, { files: 'all' });
    assert.deepEqual(changedAreas(p, STARTS), ['files']);
    assert.deepEqual(withLevel(p, 'files', 'own', STARTS), {});
  });
  it('gives an owner everything', () => {
    const p = person({ role: 'owner', perms: { files: 'none' } });
    assert.equal(levelFor(p, 'files', STARTS), 'all');
    assert.deepEqual(changedAreas(p, STARTS), []);
  });
});

describe('names', () => {
  it('makes a sign-in name', () => {
    assert.equal(idFrom('Zoë Lee'), 'zoelee');
    assert.equal(idFrom('sam.lee@example.com'), 'samlee');
    assert.equal(idFrom('9lives'), 'lives');
  });
  it('says why one is no good', () => {
    assert.ok(idProblem('sam', ['sam']).includes('already'));
    assert.ok(idProblem('local', []).includes('itself'));
    assert.ok(idProblem('Sam', []).includes('letter'));
    assert.equal(idProblem('sam-2', ['sam']), '');
  });
  it('lists people', () => {
    const n = (...x: string[]) => names(x.map((id) => ({ id, name: '' })));
    assert.equal(n(), 'Nobody yet');
    assert.equal(n('a', 'b', 'c'), 'a, b and c');
    assert.equal(n('a', 'b', 'c', 'd'), 'a, b and 2 others');
  });
});

it('checks folders', () => {
  for (const bad of ['mnt', '/', '/mnt/../etc', '/mnt//x', '/mnt/']) assert.notEqual(folderProblem(bad, []), '');
  assert.equal(folderProblem('/mnt/media', []), '');
  assert.ok(folderProblem('/mnt/media', [{ path: '/mnt/media', change: false }]).includes('already'));
});

it('likes long passwords', () => {
  assert.equal(strength('short').score, 1);
  assert.equal(strength('aaaaaaaaaaaaaaaaaaaa').score, 1);
  assert.equal(strength('a longer one').score, 2);
  assert.equal(strength('correct horse battery').score, 3);
});

it('says how someone stands', () => {
  const now = new Date('2026-12-26');
  assert.equal(standing(person({ off: true }), now)?.text, 'Switched off');
  assert.equal(standing(person({ invited: '2026-12-27' }), now)?.text, 'Invited');
  assert.equal(standing(person({}), now)?.text, 'No way to sign in');
  assert.equal(standing(person({ tailscale: 'x@example.com' }), now), null);
  assert.equal(standing(person({ tailscale: 'x@example.com', ends: '2026-12-25' }), now)?.text, 'Ended');
});

it('finds the tailnet people without an account', () => {
  const l = (login: string) => ({ login, at: '' });
  assert.deepEqual(strangers({ people: [person({ tailscale: 'a@x' })], tailnet: [l('a@x'), l('b@x'), l('c@x')], requests: [l('c@x')] }), [l('b@x')]);
});

it('calls rules strong only when they are', () => {
  const r: Rules = { tailscale: true, password: true, twoStep: 'everyone', where: 'home', wrong: '5min', stayHours: 12, askNew: true };
  assert.equal(strongRules(r, false), true);
  assert.equal(strongRules(r, true), false);
  assert.equal(strongRules({ ...r, twoStep: 'optional' }, false), false);
  assert.equal(strongRules({ ...r, twoStep: 'optional' }, false, false), true, 'no address where a password works');
});

it('lists accounts that open nothing on a panel for one person', () => {
  const people = [person({ id: 'ana', role: 'owner' }), person({ id: 'bo', role: 'owner' })];
  assert.deepEqual(leftOver({ people, owner: 'ana' }).map((p) => p.id), ['bo']);
  assert.deepEqual(leftOver({ people, owner: '' }), []);
  assert.deepEqual(leftOver({ people }), []);
});
