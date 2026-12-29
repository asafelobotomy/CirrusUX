import assert from 'node:assert/strict';
import { test } from 'node:test';
import { GAP, nearest, niceTop, points, stretches } from '../src/lib/usage/series.ts';
import { fmtBytes } from '../src/lib/format.ts';
import { childName, sameDiskAs } from '../src/lib/storage/roots.ts';
import { age, silentWhy, unusedDisks, unusedLine, type Disk } from '../src/lib/storage/disks.ts';

test('a stretch asleep breaks the line, and older samples are left out', () => {
  const list = [{ t: 0, m: 1, c: 9 }, { t: 1000, m: 1, c: 1 }, { t: 1300, m: 1 }, { t: 1600, m: 1, c: 3 }, { t: 1600 + GAP + 1, m: 1, c: 0 }];
  const p = points(list, (s) => s.c, 500);
  assert.deepEqual(p.map((x) => x.v), [1, 3, 0]);
  assert.deepEqual(stretches(p).map((s) => s.length), [2, 1]);
});

test('an axis ends on a round number at or above the highest point', () => {
  assert.deepEqual([0, 0.3, 1, 3, 70, 1e6, 2.1e6].map(niceTop), [1, 0.5, 1, 5, 100, 1e6, 5e6]);
});

test('reading a point in a gap says nothing', () => {
  const p = [{ t: 0, v: 1 }, { t: 300, v: 2 }];
  assert.equal(nearest(p, 200)?.v, 2);
  assert.equal(nearest(p, 300 + GAP + 1), null);
  assert.equal(nearest([], 5), null);
});

test('a disk\'s age in words', () => {
  assert.deepEqual([12, 24 * 40, 24 * 365 * 2.5].map(age), ['12 hours', '40 days', '2.5 years']);
});

test('a server whose disks give no health says so, and names the disks nothing uses', () => {
  const d = (o: Partial<Disk>): Disk => ({ device: 'vda', kind: 'virtual', bytes: 32e9, health: 'unknown', ...o });
  assert.match(silentWhy([]) ?? '', /No disks found/);
  assert.match(silentWhy([d({}), d({ device: 'vdb' })]) ?? '', /virtual/);
  assert.match(silentWhy([d({ kind: 'card' })]) ?? '', /don't report their health/);
  assert.equal(silentWhy([d({}), d({ device: 'sda', kind: 'hdd', health: 'ok' })]), undefined);
  const unused = unusedDisks([d({}), d({ device: 'vdb', bytes: 4e9, unused: true })]);
  assert.equal(unusedLine(unused, fmtBytes), '1 disk is not in use: vdb, 4 GB.');
  assert.match(unusedLine([...unused, d({ device: 'sdc', bytes: 2e12 })], fmtBytes), /^2 disks are not in use: vdb, 4 GB; sdc, 2\.0 TB\.$/);
});

test('folders on one disk say its free space once, and the deleted files folder has a name', () => {
  const r = (label: string, diskSize: number, diskFree: number) => ({ label, diskSize, diskFree });
  assert.deepEqual(sameDiskAs([r('Media', 31.5e9, 25.8e9), r('Apps', 31.5e9, 25.8e9), r('Folder', 2e12, 1e12), r('Archive', 31.5e9, 25.8e9), r('Gone', 0, 0)]), [undefined, 'Media', undefined, 'Media', undefined]);
  assert.equal(childName('.cirrusux-deleted'), 'Deleted files');
  assert.equal(childName('music'), 'music');
});
