import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeTip } from '../src/lib/components/tip.ts';

const phone = { width: 390, height: 800 };
const tip = { width: 300, height: 60 };

test('a tip opens under what it explains, centred on it', () => {
  assert.deepEqual(placeTip({ left: 180, top: 100, width: 20, height: 20 }, tip, phone), { left: 40, top: 126 });
});

test('a tip near a side stays on the screen', () => {
  assert.equal(placeTip({ left: 4, top: 100, width: 20, height: 20 }, tip, phone).left, 8);
  assert.equal(placeTip({ left: 366, top: 100, width: 20, height: 20 }, tip, phone).left, 82);
});

test('a tip near the bottom opens above', () => {
  assert.equal(placeTip({ left: 180, top: 770, width: 20, height: 20 }, tip, phone).top, 704);
});
