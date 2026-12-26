import assert from 'node:assert/strict';
import { test } from 'node:test';
import { GAP, nearest, niceTop, points, stretches } from '../src/lib/usage/series.ts';
import { age } from '../src/lib/storage/disks.ts';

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
