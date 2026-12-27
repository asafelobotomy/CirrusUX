import assert from 'node:assert/strict';
import { test } from 'node:test';
import { countLine, readPasswords, tokenProblem } from '../src/lib/backups/passwordsWire.ts';

test('a token is one long word, also pasted as a variable', () => {
  const t = 'pst_0123456789abcdefghij::key';
  for (const ok of [t, ` ${t}\n`, `PROTON_PASS_PERSONAL_ACCESS_TOKEN=${t}`, `export PROTON_PASS_PERSONAL_ACCESS_TOKEN="${t}"`]) assert.equal(tokenProblem(ok), '', ok);
  for (const bad of ['', 'short', `${t} ${t}`, `${t}\n${t}`]) assert.notEqual(tokenProblem(bad), '', bad);
});

test('the report is read; a server that cannot do it is null', () => {
  assert.equal(readPasswords(undefined), null);
  assert.deepEqual(readPasswords({ on: false, copies: 0 }), { on: false, copies: 0, running: undefined, last: null, good: null });
  const r = readPasswords({ on: true, copies: 2, last: { end: '2026-12-27T03:30:00Z', ok: true, items: 1, vaults: 2 } });
  assert.ok(r?.last?.end instanceof Date);
  assert.equal(countLine(r!.last!), '1 item in 2 vaults');
});
