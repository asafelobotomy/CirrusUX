import test from 'node:test';
import assert from 'node:assert/strict';
import { keepPage, takePage } from '../src/lib/afterSignin.ts';

function store() {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k), size: () => m.size };
}

test('the page asked for comes back once after signing in', () => {
  const s = store();
  keepPage('#/backups', s, 1000);
  assert.equal(takePage(s, 60_000), '#/backups');
  assert.equal(takePage(s, 60_000), '', 'only once');
  keepPage('#/git/notes/commits', s, 1000);
  assert.equal(takePage(s, 2000), '#/git/notes/commits', 'with what was open in it');
});

test('Home, setup and an empty address are not kept', () => {
  const s = store();
  for (const hash of ['', '#', '#/', '#/home', '#/setup', '#/setup/people', '#top']) keepPage(hash, s, 1000);
  assert.equal(s.size(), 0);
});

test('an old or broken note is dropped', () => {
  const s = store();
  keepPage('#/backups', s, 1000);
  assert.equal(takePage(s, 1000 + 31 * 60_000), '', 'after half an hour');
  assert.equal(s.size(), 0);
  s.setItem('cirrus.after', 'not json');
  assert.equal(takePage(s, 1000), '');
  s.setItem('cirrus.after', JSON.stringify({ hash: 'https://example.com/', at: 1000 }));
  assert.equal(takePage(s, 1000), '', 'only a page of the panel');
});
