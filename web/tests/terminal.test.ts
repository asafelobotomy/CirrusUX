import { test } from 'node:test';
import assert from 'node:assert/strict';
import { hasPanelKey, hostKeyLines, keyRefused } from '../src/lib/terminal/hints.ts';
import { inputQueue } from '../src/lib/terminal/input.ts';
import { combo, refuse, shortcutFor, SHORTCUTS, withModifiers } from '../src/lib/terminal/keys.ts';
import { cleanPaste, osc52, runsAtOnce } from '../src/lib/terminal/paste.ts';
import { panelScheme, SCHEMES } from '../src/lib/terminal/schemes.ts';
import { Stream } from '../src/lib/terminal/stream.ts';
import { contrast } from '../src/lib/theme/contrast.ts';
import { BUILT_IN_THEMES } from '../src/lib/theme/themes.ts';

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

const press = (key: string, code: string, mods = '') => ({
  key, code, ctrlKey: mods.includes('C'), shiftKey: mods.includes('S'), altKey: mods.includes('A'), metaKey: mods.includes('M'),
});

test('a key press is written the same on any keyboard', () => {
  assert.equal(combo(press('F', 'KeyF', 'CS')), 'Ctrl+Shift+F');
  assert.equal(combo(press('А', 'KeyF', 'CS')), 'Ctrl+Shift+F'); // Cyrillic
  assert.equal(combo(press('q', 'KeyA', 'C')), 'Ctrl+Q'); // AZERTY: what the key says
  assert.equal(combo(press('+', 'Equal', 'CS')), 'Ctrl+=');
  assert.equal(combo(press(')', 'Digit0', 'CS')), 'Ctrl+Shift+0');
  assert.equal(combo(press('ArrowLeft', 'ArrowLeft', 'CS')), 'Ctrl+Shift+Left');
  assert.equal(combo(press('Control', 'ControlLeft', 'C')), null);
  assert.equal(combo({ ...press('@', 'KeyQ', 'CA'), getModifierState: (k) => k === 'AltGraph' }), null);
});

test('shortcuts leave the keys shells use alone', () => {
  for (const k of 'abcdefghijklmnopqrstuvwxyz') assert.equal(shortcutFor(press(k, `Key${k.toUpperCase()}`, 'C'), {}), null, `Ctrl+${k}`);
  const defaults = SHORTCUTS.map((s) => s.keys);
  assert.equal(new Set(defaults).size, defaults.length);
  for (const s of SHORTCUTS) assert.equal(refuse(s.keys, s.id, {}), '', s.name);
});

test('a shortcut can be changed, switched off, and not doubled', () => {
  const own = { find: 'Ctrl+Alt+F', clear: '' };
  assert.equal(shortcutFor(press('f', 'KeyF', 'CA'), own), 'find');
  assert.equal(shortcutFor(press('F', 'KeyF', 'CS'), own), null);
  assert.equal(shortcutFor(press('L', 'KeyL', 'CS'), own), null);
  assert.match(refuse('Ctrl+Shift+C', 'find', {}), /Copy has/);
  assert.match(refuse('Ctrl+R', 'find', {}), /Shells use/);
  assert.match(refuse('Ctrl+Shift+T', 'find', {}), /Browsers keep/);
  assert.match(refuse('F', 'find', {}), /Start with/);
  assert.equal(refuse('F8', 'find', {}), '');
});

test('Ctrl and Alt on the key row', () => {
  assert.equal(withModifiers('c', true, false), '\x03');
  assert.equal(withModifiers('[', true, false), '\x1b');
  assert.equal(withModifiers('b', false, true), '\x1bb');
  assert.equal(withModifiers('\x1b[A', true, false), '\x1b[A');
});

test('a paste carries no escape codes, and asks when it would run', () => {
  assert.equal(cleanPaste('ls\x1b[201~\r\nrm\tx\x9b\x03'), 'ls[201~\nrm\tx');
  assert.equal(runsAtOnce('a\nb', false), true);
  assert.equal(runsAtOnce('a\nb', true), false);
  assert.equal(runsAtOnce('a', false), false);
});

test('programs can copy, and never read the clipboard', () => {
  assert.equal(osc52(`c;${btoa('hi')}`), 'hi');
  assert.equal(osc52('c;?'), null);
  assert.equal(osc52('c;%%'), null);
  assert.equal(osc52('c'), null);
});

test('every color scheme names all its colors', () => {
  for (const s of [...SCHEMES, ...BUILT_IN_THEMES.map((t) => panelScheme(t))]) {
    const c = Object.values(s.theme);
    assert.equal(c.length, 21, s.name);
    for (const x of c) assert.match(String(x), /^#([0-9a-f]{6}|[0-9a-f]{8})$/i, s.name);
    assert.ok(contrast(s.theme.background!, s.theme.foreground!) > 4, s.name);
  }
});

/** A gateway holding one session's output; each answer is cut after `cut` bytes. */
function gateway(output: string, opts: { from?: number; end?: number; cut?: number } = {}) {
  const asked: number[] = [];
  const all = bytes(output);
  const get = (from: number) => {
    asked.push(from);
    if (from >= all.length) return Promise.resolve(new Response('gone', { status: 404 }));
    const start = Math.max(from, opts.from ?? 0);
    const part = all.slice(start, opts.cut ? start + opts.cut : undefined);
    return Promise.resolve(new Response(part, { headers: { 'X-Cirrus-From': `${start}`, 'X-Cirrus-End': `${opts.end ?? 0}` } }));
  };
  const seen: { text: string; old: boolean }[] = [];
  let gaps = 0;
  const stream = new Stream({
    get, wait: () => Promise.resolve(), state: () => undefined, gap: () => gaps++,
    data: async (b, old) => void seen.push({ text: text(b), old }),
  });
  return { stream, asked, seen, get gaps() { return gaps; }, get shown() { return seen.map((s) => s.text).join(''); } };
}

test('a lost connection carries on where it stopped', async () => {
  const g = gateway('hello world', { cut: 4 });
  assert.deepEqual(await g.stream.run(), { why: 'ended' });
  assert.deepEqual(g.asked, [0, 4, 8, 11]);
  assert.equal(g.shown, 'hello world');
  assert.equal(g.gaps, 0);
});

test('a page being closed does not ask for the session again', async () => {
  let asked = 0;
  const stream: Stream = new Stream({
    // Firefox cuts the requests of a page it closes.
    get: () => (asked++, Promise.reject(new TypeError('NetworkError'))),
    wait: async () => stream.stop(),
    state: () => undefined, gap: () => undefined, data: async () => undefined,
  });
  assert.deepEqual(await stream.run(), { why: 'stopped' });
  assert.equal(asked, 1);
});

test('what came out before is told from what is new', async () => {
  const g = gateway('oldnew', { end: 3 });
  await g.stream.run();
  assert.deepEqual(g.seen, [{ text: 'old', old: true }, { text: 'new', old: false }]);
  const fresh = gateway('oldnew', { end: 3 });
  await fresh.stream.run({ fresh: true });
  assert.deepEqual(fresh.seen, [{ text: 'oldnew', old: false }]);
});

test('output that is gone starts a clean screen', async () => {
  const g = gateway('0123456789', { from: 6 });
  await g.stream.run();
  assert.equal(g.gaps, 1);
  assert.equal(g.shown, '6789');
});

test('another window keeps its terminal until asked', async () => {
  const takes: boolean[] = [];
  const deps = {
    get: async (_: number, take: boolean) => (takes.push(take), new Response('open', { status: 409 })),
    wait: () => Promise.resolve(), state: () => undefined, gap: () => undefined, data: async () => undefined,
  };
  assert.deepEqual(await new Stream(deps).run(), { why: 'elsewhere' });
  assert.deepEqual(takes, [false, false]);
  const refused = new Stream({ ...deps, get: async () => new Response('cross-site request refused\n', { status: 403 }) });
  assert.deepEqual(await refused.run(), { why: 'refused', message: 'cross-site request refused' });
});

test('an account takes the panel key only when it lists that very key', () => {
  const panel = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIpanel cirrusux-terminal@gateway\n';
  const key = (pub: string) => ({ type: 'ssh-ed25519', fingerprint: 'SHA256:x', public: pub });
  assert.equal(hasPanelKey({ keys: [key('ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIpanel')] }, panel), true);
  assert.equal(hasPanelKey({ keys: [key('ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIlaptop')] }, panel), false);
  assert.equal(hasPanelKey({ keys: [] }, panel), false);
  assert.equal(hasPanelKey(undefined, panel), false);
  // No key from the gateway: nothing to compare, so nothing is claimed.
  assert.equal(hasPanelKey({ keys: [key(' ')] }, ''), false);
});

test('a refused key is told from other endings', () => {
  assert.equal(keyRefused('alice@homeserver: Permission denied (publickey).\n\n[session ended, press Enter to connect again]\n'), true);
  assert.equal(keyRefused('alice@homeserver: Permission denied (publickey,keyboard-interactive).\n'), true);
  assert.equal(keyRefused('alice@homeserver: Permission denied (password).\n'), false);
  assert.equal(keyRefused('$ cat /root/x\ncat: /root/x: Permission denied\n$ exit\nlogout\n'), false);
  // Long ago in the same terminal doesn't count.
  assert.equal(keyRefused('Permission denied (publickey).\n' + 'line\n'.repeat(20)), false);
  assert.equal(keyRefused(''), false);
});

test('host keys read as ssh shows them', () => {
  assert.deepEqual(hostKeyLines([
    { type: 'ssh-ed25519', fingerprint: 'SHA256:aaa' }, { type: 'ecdsa-sha2-nistp256', fingerprint: 'SHA256:bbb' },
    { type: 'ssh-rsa', fingerprint: 'SHA256:ccc' }, { type: 'ssh-new', fingerprint: 'SHA256:ddd' },
  ]), ['ED25519 SHA256:aaa', 'ECDSA SHA256:bbb', 'RSA SHA256:ccc', 'ssh-new SHA256:ddd']);
  assert.deepEqual(hostKeyLines(undefined), []);
});
