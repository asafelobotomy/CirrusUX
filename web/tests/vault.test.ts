import { test } from 'node:test';
import assert from 'node:assert/strict';
import { describe, grouped, type Secret } from '../src/lib/vault/describe.ts';

const list: Secret[] = [
  { kind: 'app', name: 'web', for: 'Picard', app: 'picard', login: true, user: 'admin' },
  { kind: 'app', name: 'db', for: 'Immich', app: 'immich', removed: true },
  { kind: 'proton', name: 'token' },
  { kind: 'build', name: 'DEPLOY', for: 'site' },
  { kind: 'setting', name: 'CIRRUS_AGENT_TOKEN', for: 'agent.env' },
  { kind: 'something-new', name: 'later/secret' },
];

test('every secret is in one card, also a kind the page does not know', () => {
  const g = grouped(list);
  assert.equal(g.reduce((n, x) => n + x.secrets.length, 0), list.length);
  assert.ok(g.at(-1)!.secrets.some((v) => v.kind === 'something-new'));
});

test('a secret says what it is and where to change it', () => {
  assert.deepEqual(describe(list[0]), { title: 'Picard: sign-in password', detail: 'Sign in as admin', to: { route: 'apps', sub: 'picard' } });
  assert.equal(describe(list[1]).to, undefined); // removed: nowhere to go
  assert.equal(describe(list[5]).title, 'later/secret');
});
