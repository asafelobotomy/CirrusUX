import assert from 'node:assert/strict';
import { test } from 'node:test';
import { bech32, checkKey, unbech32 } from '../src/lib/backups/ageKey.ts';
import { countLine, readPasswords, readProgress, tokenProblem } from '../src/lib/backups/passwordsWire.ts';

test('a token is one long word, also pasted as a variable', () => {
  const t = 'pst_0123456789abcdefghij::key';
  for (const ok of [t, ` ${t}\n`, `PROTON_PASS_PERSONAL_ACCESS_TOKEN=${t}`, `export PROTON_PASS_PERSONAL_ACCESS_TOKEN="${t}"`]) assert.equal(tokenProblem(ok), '', ok);
  for (const bad of ['', 'short', `${t} ${t}`, `${t}\n${t}`]) assert.notEqual(tokenProblem(bad), '', bad);
});

test('the report is read; a server that cannot do it is null', () => {
  assert.equal(readPasswords(undefined), null);
  assert.deepEqual(readPasswords({ on: false, copies: 0 }), { on: false, copies: 0, running: undefined, keys: [], last: null, good: null });
  const r = readPasswords({ on: true, copies: 2, last: { end: '2026-12-27T03:30:00Z', ok: true, items: 1, vaults: 2 } });
  assert.ok(r?.last?.end instanceof Date);
  assert.equal(countLine(r!.last!), '1 item in 2 vaults');
});

// A pair age-keygen made for this test; it locks nothing.
const PUB = 'age1dg8ta2efktv2nedvejk7v6ylw68hwwuyqczf7xhquxqlz45nvvpqllq2tt';
const KEY = ['AGE', 'SECRET', 'KEY', '1NAWL6RQA5RQ22LYP9GYF5AFZQ0SJX9DH6ZHM2Q78CPXV7TQUZEYQM48JAV'].join('-');

test('a backup key is checked in the browser', async () => {
  assert.equal(await checkKey(KEY, ['age1other', PUB]), 'right');
  assert.equal(await checkKey(`# created: today\n# public key: ${PUB}\n${KEY}\n`, [PUB]), 'right');
  assert.equal(await checkKey(KEY, ['age1other']), 'other');
  assert.equal(await checkKey(KEY.slice(0, -1) + (KEY.endsWith('Q') ? 'P' : 'Q'), [PUB]), 'broken');
  assert.equal(await checkKey(PUB, [PUB]), 'broken');
  assert.equal(bech32(unbech32(PUB, 'age')!, 'age'), PUB);
});

test('only a page of Proton is shown to sign in at', () => {
  const url = 'https://account.proton.me/desktop/login?x=1#y';
  assert.equal(readProgress(JSON.stringify({ step: 'open', url }))?.url, url);
  for (const bad of ['https://proton.me.example.com/', 'javascript:alert(1)', 'http://proton.me/']) assert.equal(readProgress(JSON.stringify({ step: 'open', url: bad }))?.url, undefined, bad);
  assert.equal(readProgress('{}')?.step, '');
  assert.equal(readProgress(undefined), null);
});
