import test from 'node:test';
import assert from 'node:assert/strict';
import { sorted, sumOf, withSizes, type Entry } from '../src/lib/files/files.ts';
import { line, mediaOf, thumbURL, thumbWay, viewURL } from '../src/lib/files/media.ts';

const e = (name: string, size = 10, type: Entry['type'] = 'file', o: Partial<Entry> = {}): Entry =>
  ({ name, type, size, modified: '2026-01-01T00:00:00Z', owner: 'a', group: 'a', mode: '644', ...o });

test('what can be opened in the page', () => {
  assert.equal(mediaOf(e('A.JPG')), 'picture');
  assert.equal(mediaOf(e('film.mkv')), 'video');
  assert.equal(mediaOf(e('song.flac')), 'audio');
  for (const x of [e('notes.txt'), e('mp4'), e('page.html'), e('film.mkv.part'), e('x.jpg', 0, 'folder'), e('x.jpg', 1, 'link'), e('x.jpg', 1, 'file', { locked: 'no' })]) assert.equal(mediaOf(x), '', x.name);
});
test('how a thumbnail is made', () => {
  assert.equal(thumbWay(e('a.png')), 'server');
  assert.equal(thumbWay(e('a.png', 1e9)), '');
  assert.equal(thumbWay(e('a.webp')), 'itself');
  assert.equal(thumbWay(e('a.webp', 9e6)), '');
  assert.equal(thumbWay(e('a.mp4', 9e9)), 'frame');
  assert.equal(thumbWay(e('a.mp3')), '');
});
test('addresses hold any name, and a changed file has a new one', () => {
  assert.equal(viewURL('/srv/a&b#c.jpg'), '/api/files/view?path=%2Fsrv%2Fa%26b%23c.jpg');
  assert.notEqual(thumbURL('/a.jpg', e('a.jpg', 1)), thumbURL('/a.jpg', e('a.jpg', 2)));
});
test('folder sizes', () => {
  const list = [e('small', 0, 'folder'), e('big', 0, 'folder'), e('constructor', 0, 'folder'), e('f', 5)];
  const s = { path: '/', total: { size: 0, files: 0 }, folders: { small: { size: 7, files: 1 }, big: { size: 90, files: 3 } } };
  const l = withSizes(list, s);
  assert.deepEqual(sorted(l, 'size', true).map((x) => x.name), ['big', 'small', 'constructor', 'f']);
  assert.deepEqual(sumOf(l), { size: 102, files: 5, more: true }, 'one folder is not counted');
  assert.deepEqual(sumOf(l.filter((x) => x.name !== 'constructor')), { size: 102, files: 5, more: false });
  assert.equal(withSizes(list, null), list);
});
test('only so many jobs go at once, and unwanted ones are passed over', async () => {
  const turn = line(2);
  let going = 0, most = 0;
  const did: number[] = [];
  const stop = new AbortController();
  const job = (n: number) => async () => { most = Math.max(most, ++going); await new Promise((r) => setTimeout(r, 2)); going--; did.push(n); };
  const all = [0, 1, 2, 3, 4, 5].map((n) => turn(job(n), n === 3 ? stop.signal : new AbortController().signal));
  stop.abort();
  const r = await Promise.allSettled(all);
  assert.deepEqual([most, going], [2, 0]);
  assert.deepEqual(did, [0, 1, 2, 4, 5]);
  assert.equal(r[3].status, 'rejected');
});
