import test from 'node:test';
import assert from 'node:assert/strict';
import { clockText, current, featureBlocked, fromDraft, hostChanges, howOften, nameError, nextRun, ordinal, featureOn, pageLines, panelChanges, scheduleError, scheduleText, serverLines, serverTopics, signinLine, toDraft, wallClock, withFeature } from '../src/lib/setup/plan.ts';
import type { SetupView } from '../src/lib/setup/types.ts';

const view = (): SetupView => ({
  open: true, state: 'pending', reopen: 'sudo cirrusux-setup panel-setup',
  server: { managed: true, role: 'single', sleeps: true, sleep: 30, backups: true, backup: { every: 'day', times: ['03:30'] }, keep: 7, scans: true, scan: 'weekly', apps: true, firewall: true, tailscale: true, pages: ['git'] },
  pages: { on: ['git'], can: ['git', 'builds', 'terminal', 'accounts', 'files', 'network'], closed: [] },
  panel: { name: 'homeserver', updateCheck: true, assistant: 'off', assistantReady: true, assistantName: 'Assistant' },
  tailscale: { on: true, can: true },
});

test('schedules in words', () => {
  assert.equal(scheduleText({ every: 'day', times: ['03:30'] }), 'every day at 03:30');
  assert.equal(scheduleText({ every: 'week', days: ['Sun', 'Mon', 'Wed'], times: ['15:00', '03:30'] }), 'Mon, Wed and Sun at 03:30 and 15:00');
  assert.equal(scheduleText({ every: 'week', days: ['Sun'], times: ['00:05'] }, true), 'every Sunday at 12:05 am');
  assert.equal(scheduleText({ every: 'month', day: 22, times: ['12:00'] }, true), 'on the 22nd of each month at 12:00 pm');
  assert.deepEqual([1, 2, 3, 4, 11, 12, 13, 21, 28].map(ordinal), ['1st', '2nd', '3rd', '4th', '11th', '12th', '13th', '21st', '28th']);
  assert.equal(howOften({ every: 'week', days: ['Mon', 'Fri'], times: ['01:00', '02:00'] }), '4 times a week');
  assert.equal(howOften({ every: 'month', day: 1, times: ['01:00'] }), 'once a month');
  assert.equal(clockText('23:09', true), '11:09 pm');
});

test('the next backup, by the server’s own clock', () => {
  const sat = new Date(Date.UTC(2026, 11, 26, 12, 0));
  assert.equal(nextRun({ every: 'day', times: ['03:30'] }, sat), 'tomorrow at 03:30');
  assert.equal(nextRun({ every: 'day', times: ['03:30', '18:00'] }, sat), 'today at 18:00');
  assert.equal(nextRun({ every: 'week', days: ['Wed'], times: ['03:30'] }, sat), 'Wednesday at 03:30');
  assert.equal(nextRun({ every: 'week', days: ['Sat'], times: ['12:00'] }, sat), '2 January at 12:00', 'this very minute has gone');
  assert.equal(nextRun({ every: 'month', day: 25, times: ['03:30'] }, sat), '25 January at 03:30');
  assert.equal(nextRun({ every: 'week', days: [], times: ['03:30'] }, sat), '');
  assert.equal(wallClock(new Date('2026-07-01T23:30:00Z'), 'Europe/London').toISOString(), '2026-07-02T00:30:00.000Z');
  assert.equal(wallClock(new Date('2026-07-01T23:30:00Z'), 'Not/AZone').toISOString(), '2026-07-01T23:30:00.000Z');
});

test('a schedule that can’t run is said, not sent', () => {
  assert.equal(scheduleError({ every: 'week', days: [], times: ['03:30'] }), 'Choose at least one day.');
  assert.equal(scheduleError({ every: 'day', times: [''] }), 'Fill in every time.');
  assert.equal(scheduleError({ every: 'day', times: ['03:30', '03:30'] }), 'Each time only once.');
  assert.equal(scheduleError({ every: 'day', times: ['03:30'] }), '');
});

test('answers left as they are change nothing', () => {
  const v = view(), a = current(v);
  assert.deepEqual(hostChanges(a, v), {});
  assert.deepEqual(panelChanges(a, v), {});
  assert.deepEqual(toDraft(a, v), {});
  assert.equal([...serverLines(a, v, scheduleText), ...pageLines(a, v, [])].some((l) => l.change), false);
});

test('only what differs is sent, and a schedule is tidied first', () => {
  const v = view(), a = current(v);
  a.sleep = 0;
  a.backup = { every: 'week', days: ['Sun', 'Mon'], day: 3, times: ['15:00', '03:30'] };
  a.updateCheck = false;
  a.pages = withFeature(a.pages, 'files', true);
  assert.deepEqual(hostChanges(a, v), { sleep: 0, backup: { every: 'week', days: ['Mon', 'Sun'], times: ['03:30', '15:00'] }, pages: ['files', 'git'] });
  assert.deepEqual(panelChanges(a, v), { updateCheck: 'off' });
  a.backup = { every: 'day', days: ['Mon'], times: ['03:30'] };
  assert.equal('backup' in hostChanges(a, v), false, 'days left from another choice are not a change');
});

test('a schedule from the terminal stays until another is chosen', () => {
  const v = view();
  v.server!.backup = undefined;
  assert.equal('backup' in hostChanges(current(v), v), false);
});

test('kept answers come back over how things are now', () => {
  const v = view(), a = current(v);
  a.keep = 30;
  a.pages = ['git', 'terminal'];
  const kept = toDraft(a, v);
  assert.deepEqual(kept, { keep: 30, pages: ['git', 'terminal'] });
  assert.deepEqual(fromDraft(kept, v), a);
  assert.deepEqual(fromDraft({ keep: 'x', pages: 'git', backup: 5, other: 1 }, v), current(v), 'nonsense is dropped');
  const later = view();
  later.pages.can = [];
  assert.deepEqual(fromDraft(kept, later).pages, ['git'], 'a page that can’t be switched on any more is dropped');
});

test('builds need Git hosting, and pages need an open window', () => {
  assert.deepEqual(withFeature([], 'builds', true).sort(), ['builds', 'git']);
  assert.deepEqual(withFeature(['git', 'builds'], 'git', false), []);
  const v = view();
  assert.equal(featureBlocked(v, 'terminal'), '');
  v.pages.can = [];
  assert.equal(featureBlocked(v, 'terminal'), 'closed');
  assert.equal(featureBlocked(v, 'git'), '', 'on already');
  v.server!.apps = false;
  assert.equal(featureBlocked(v, 'builds'), 'apps');
});

test('the server’s name follows the gateway’s rule', () => {
  for (const ok of ['homeserver', "Ana's box", 'höme 2']) assert.equal(nameError(ok), '', ok);
  for (const bad of ['', ' ', '-x', '<b>', 'x'.repeat(41)]) assert.notEqual(nameError(bad), '', bad);
});

test('the review says which sign-in there is, not what the step offers', () => {
  assert.equal(signinLine({ account: true, password: true, twoStep: true }, true), 'Account, password and codes: already saved');
  assert.equal(signinLine({ account: true, password: true, twoStep: false }, true), 'Account and password: already saved');
  assert.match(signinLine({ account: false, password: false, twoStep: false }, true), /^No account of your own yet/);
  assert.match(signinLine({ account: false, password: false, twoStep: false }, false), /^No account of your own:/);
  assert.equal(signinLine(null, true), 'Saved as you went');
});

test('the Server step names only what this server has', () => {
  const h = view().server!;
  assert.equal(serverTopics(h, 'checks'), 'Sleep, backups and checks');
  assert.equal(serverTopics({ ...h, sleeps: false }, 'checks'), 'Backups and checks');
  assert.equal(serverTopics({ ...h, sleeps: false, backups: false }, 'update checks'), 'Update checks');
  assert.equal(serverTopics(null, 'checks'), 'Sleep, backups and checks', 'before the first report');
});

test('file transfer and the file manager are told apart', () => {
  const v = view();
  v.pages.on = ['git', 'accounts'];
  const a = current(v);
  assert.equal(featureOn(a.pages, 'accounts'), true);
  assert.equal(featureOn(a.pages, 'files'), false);
  const lines = pageLines(a, v, []).map((l) => l.text);
  assert.ok(lines.includes('Git hosting, Accounts and File transfer stay on'), lines.join(' | '));
  assert.ok(lines.some((l) => l.includes('File manager') && l.endsWith('stay off')), lines.join(' | '));
});
