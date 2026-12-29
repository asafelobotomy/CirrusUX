import { test } from 'node:test';
import assert from 'node:assert/strict';
import { asText, byDay, viaOther } from '../src/lib/activity/days.ts';

const midnight = (d: Date) => Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate());
const e = (at: string, what: string, undo?: string) => ({ at: new Date(at), who: 'you', what, undo });

test('changes are grouped by day, newest first', () => {
  const g = byDay([e('2026-10-31T11:00:00Z', 'b'), e('2026-11-01T20:00:00Z', 'a'), e('2026-10-31T03:00:00Z', 'c')], midnight);
  assert.deepEqual(g.map((x) => x.list.map((y) => y.what)), [['a'], ['b', 'c']]);
  assert.deepEqual(byDay([], midnight), []);
});

test('the file has one line for each change, whatever the text holds', () => {
  const t = asText([e('2026-11-01T20:00:00Z', 'Moved\nnotes', 'move it back')], (d) => d.toISOString().slice(0, 10));
  assert.equal(t, '2026-11-01\tyou\tMoved notes (to undo: move it back)\n');
});

test('the file says how a change ended', () => {
  const t = asText([{ ...e('2026-11-01T20:00:00Z', 'Ran a command'), result: 'exit code 3' }], () => 'then');
  assert.equal(t, 'then\tyou\tRan a command (exit code 3)\n');
});

test('a change by the command line tool or an app says so itself', () => {
  assert.equal(viaOther('Started a system backup (from the command line, laptop)'), true);
  assert.equal(viaOther('Restarted jellyfin (by the app Notes helper)'), true);
  assert.equal(viaOther('Restarted jellyfin (by the app Notes helper) (no answer)'), true);
  assert.equal(viaOther('Started a system backup'), false);
  assert.equal(viaOther('Renamed "by the app x" (old) to new'), false);
});
