import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

// Runs the real worker file with a stand-in for the browser's worker scope,
// and reports what it does with one request: 'network' when it leaves the
// request to the browser, 'worker' when it answers itself.
function worker(): (path: string, init?: { method?: string; mode?: string }) => 'network' | 'worker' {
  const handlers: Record<string, (e: unknown) => void> = {};
  const never = new Promise(() => {});
  const scope = {
    location: { href: 'https://homeserver.example/sw.js?v=1.2.3', origin: 'https://homeserver.example' },
    addEventListener: (name: string, fn: (e: unknown) => void) => (handlers[name] = fn),
  };
  const cache = { match: () => never, put: () => never, addAll: () => never };
  const context = vm.createContext({
    self: scope,
    URL,
    Request: class {
      url: string;
      constructor(url: string) {
        this.url = url;
      }
    },
    caches: { open: async () => cache, keys: async () => [] },
    fetch: () => never,
  });
  vm.runInContext(readFileSync(new URL('../public/sw.js', import.meta.url), 'utf8'), context);
  return (path, init = {}) => {
    let answered = false;
    handlers.fetch({
      request: { url: 'https://homeserver.example' + path, method: init.method ?? 'GET', mode: init.mode ?? 'navigate', clone: () => ({ json: () => never }) },
      respondWith: () => (answered = true),
    });
    return answered ? 'worker' : 'network';
  };
}

test('every step of signing in goes to the gateway, not the saved app', () => {
  const ask = worker();
  for (const path of [
    '/signin',
    '/signin?next=%2F',
    '/signin/next',
    '/signin/next?x=1',
    '/cli/signin',
    '/cli/signin?port=1234&state=abc',
    '/cli/key',
    '/join/abcdef',
    '/oauth/authorize?client_id=x',
    '/oauth/approve',
    '/.well-known/oauth-authorization-server',
    '/mcp',
    '/git/someone/thing.git/info/refs?service=git-upload-pack',
    '/api/files/list',
    '/agent/commands',
  ]) {
    assert.equal(ask(path), 'network', path);
  }
});

test('the panel itself, and what it saves for offline, still come from the worker', () => {
  const ask = worker();
  assert.equal(ask('/'), 'worker');
  assert.equal(ask('/index.html'), 'worker');
  assert.equal(ask('/signing-keys'), 'worker', 'only whole path parts count');
  assert.equal(ask('/climate'), 'worker');
  assert.equal(ask('/api/state', { mode: 'cors' }), 'worker');
  assert.equal(ask('/assets/app-abc123.js', { mode: 'no-cors' }), 'worker');
  assert.equal(ask('/api/ui', { method: 'PUT', mode: 'cors' }), 'worker');
});

test('anything that changes the server goes to the gateway', () => {
  const ask = worker();
  assert.equal(ask('/signin', { method: 'POST' }), 'network');
  assert.equal(ask('/signin/next', { method: 'POST' }), 'network');
  assert.equal(ask('/signout', { method: 'POST' }), 'network');
  assert.equal(ask('/api/actions', { method: 'POST', mode: 'cors' }), 'network');
});

// Runs the worker's answer to one read the panel saves, with the gateway
// answering `status`, and reports which saved data it threw away.
async function savedAfter(status: number): Promise<string[]> {
  const handlers: Record<string, (e: unknown) => void> = {};
  const dropped: string[] = [];
  const res = { ok: status >= 200 && status < 300, status, clone: () => res };
  const context = vm.createContext({
    self: {
      location: { href: 'https://homeserver.example/sw.js?v=1.2.3', origin: 'https://homeserver.example' },
      addEventListener: (name: string, fn: (e: unknown) => void) => (handlers[name] = fn),
    },
    URL,
    caches: {
      open: async () => ({ match: async () => undefined, put: async () => {} }),
      delete: async (name: string) => dropped.push(name),
    },
    fetch: async () => res,
  });
  vm.runInContext(readFileSync(new URL('../public/sw.js', import.meta.url), 'utf8'), context);
  let answer: Promise<unknown> = Promise.resolve();
  handlers.fetch({
    request: { url: 'https://homeserver.example/api/state', method: 'GET', mode: 'cors' },
    respondWith: (p: Promise<unknown>) => (answer = p),
  });
  assert.equal(await answer, res);
  return dropped;
}

test('what was saved about the server goes when the sign-in has ended', async () => {
  assert.deepEqual(await savedAfter(200), []);
  assert.deepEqual(await savedAfter(502), [], 'a gateway that is down is no reason');
  assert.deepEqual(await savedAfter(401), ['cirrusux-data']);
  assert.deepEqual(await savedAfter(403), ['cirrusux-data']);
});
