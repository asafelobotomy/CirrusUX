import { test } from 'node:test';
import assert from 'node:assert/strict';
import { inputQueue } from '../src/lib/terminalInput.ts';

const bytes = (s: string) => new TextEncoder().encode(s);
const text = (b: Uint8Array) => new TextDecoder().decode(b);

/** A fake gateway whose requests finish only when released. */
function slowGateway() {
  const got: string[] = [];
  const release: (() => void)[] = [];
  const post = (body: Uint8Array) => {
    got.push(text(body));
    return new Promise<void>((done) => release.push(done));
  };
  const tick = () => new Promise((r) => setTimeout(r, 0));
  return { got, release, post, tick };
}

test('keys typed while a request is in flight go together, in order', async () => {
  const g = slowGateway();
  const push = inputQueue(g.post);
  push(bytes('l'));
  push(bytes('s'));
  push(bytes(' -la'));
  push(bytes('\r'));
  assert.deepEqual(g.got, ['l']);
  g.release.shift()!();
  await g.tick();
  assert.deepEqual(g.got, ['l', 's -la\r']);
  g.release.shift()!();
  await g.tick();
  push(bytes('x'));
  assert.deepEqual(g.got, ['l', 's -la\r', 'x']);
});

test('a large paste is cut to the request limit and nothing is lost', async () => {
  const g = slowGateway();
  const push = inputQueue(g.post, 4);
  push(bytes('abcdefghij'));
  push(bytes('kl'));
  for (let i = 0; i < 5; i++) {
    g.release.shift()?.();
    await g.tick();
  }
  assert.deepEqual(g.got, ['abcd', 'efgh', 'ijkl']);
});

test('a failed request does not stop later keys', async () => {
  const got: string[] = [];
  let fail = true;
  const push = inputQueue((body) => {
    got.push(text(body));
    if (fail) {
      fail = false;
      return Promise.reject(new Error('offline'));
    }
    return Promise.resolve();
  });
  push(bytes('a'));
  push(bytes('b'));
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(got, ['a', 'b']);
});
