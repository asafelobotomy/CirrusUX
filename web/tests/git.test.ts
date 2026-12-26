import { test } from 'node:test';
import assert from 'node:assert/strict';
import { gitHref, parseGitRoute, parsePatch, pathTrail, validRepoName } from '../src/lib/git/diff.ts';
import { fmtBytes } from '../src/lib/format.ts';
import { fmtBuildTime, isOver, modeArgs, pipelineFile, pipelineNames, pushMode, scheduleMode, settingsArgs, validTagFrom, stateText, stateTone, stillChanging, took, type BuildRun } from '../src/lib/git/builds.ts';
import { commitRun, coverageMove, failedBefore, percent, testsLine } from '../src/lib/git/results.ts';
import { codeHref, codeRoute, grouped, reportText, splitCode } from '../src/lib/git/codes.ts';
import { isPrerelease, nextTag, validRefName } from '../src/lib/git/tagName.ts';
import { ruleArgs, ruleWords, validGitHubURL, validHours } from '../src/lib/git/mirror.ts';

test('a patch splits into numbered lines', () => {
  const patch = [
    'diff --git a/a.txt b/a.txt',
    'index 1..2 100644',
    '--- a/a.txt',
    '+++ b/a.txt',
    '@@ -3,2 +3,3 @@ heading',
    ' same',
    '-old',
    '+new',
    '+added',
    '@@ -10 +11 @@',
    ' tail',
    '\\ No newline at end of file',
  ].join('\n');
  const lines = parsePatch(patch);
  assert.deepEqual(lines, [
    { kind: 'hunk', text: '@@ -3,2 +3,3 @@ heading' },
    { kind: 'ctx', text: 'same', old: 3, new: 3 },
    { kind: 'del', text: 'old', old: 4 },
    { kind: 'add', text: 'new', new: 4 },
    { kind: 'add', text: 'added', new: 5 },
    { kind: 'hunk', text: '@@ -10 +11 @@' },
    { kind: 'ctx', text: 'tail', old: 10, new: 11 },
    { kind: 'ctx', text: '\\ No newline at end of file' },
  ]);
});

test('a binary or empty patch has no lines', () => {
  assert.deepEqual(parsePatch('diff --git a/p.png b/p.png\nBinary files /dev/null and b/p.png differ\n'), []);
  assert.deepEqual(parsePatch(''), []);
});

test('a path becomes a trail of folders', () => {
  assert.deepEqual(pathTrail(''), []);
  assert.deepEqual(pathTrail('a/b'), [
    { name: 'a', path: 'a' },
    { name: 'b', path: 'a/b' },
  ]);
});

test('git routes round-trip', () => {
  const cases: [string, ReturnType<typeof parseGitRoute>][] = [
    ['', { tab: 'files' }],
    ['notes', { repo: 'notes', tab: 'files' }],
    ['notes/files/main/src/a%20b.go', { repo: 'notes', tab: 'files', ref: 'main', path: 'src/a b.go' }],
    ['notes/files/feature%2Fx', { repo: 'notes', tab: 'files', ref: 'feature/x' }],
    ['notes/commits/dev', { repo: 'notes', tab: 'commits', ref: 'dev' }],
    ['notes/commit/abc123', { repo: 'notes', tab: 'commit', sha: 'abc123' }],
    ['notes/branches', { repo: 'notes', tab: 'branches' }],
    ['notes/tags', { repo: 'notes', tab: 'tags' }],
    ['notes/releases', { repo: 'notes', tab: 'releases' }],
    ['notes/settings', { repo: 'notes', tab: 'settings' }],
  ];
  for (const [sub, route] of cases) {
    assert.deepEqual(parseGitRoute(sub), route, sub);
    assert.equal(gitHref(route), '#/git' + (sub ? '/' + sub : ''), sub);
  }
  assert.deepEqual(parseGitRoute('notes/nonsense'), { repo: 'notes', tab: 'files' });
});

test('repository names follow the gateway rules', () => {
  for (const ok of ['notes', 'my-app', 'a.b_c', 'x', 'a'.repeat(64)]) assert.ok(validRepoName(ok), ok);
  for (const bad of ['', '-x', '.x', 'X', 'a/b', 'x.git', '.trash', 'a'.repeat(65), 'a b']) assert.ok(!validRepoName(bad), bad);
});

test('file sizes keep small files readable', () => {
  assert.equal(fmtBytes(96, false, true), '96 B');
  assert.equal(fmtBytes(2048, false, true), '2.0 kB');
  assert.equal(fmtBytes(52_000, false, true), '52 kB');
  assert.equal(fmtBytes(1_048_577, false, true), '1.0 MB');
});

test('build routes go to and from addresses', () => {
  assert.deepEqual(parseGitRoute('notes/builds'), { repo: 'notes', tab: 'builds' });
  assert.deepEqual(parseGitRoute('notes/build/0123456789abcdef'), { repo: 'notes', tab: 'build', build: '0123456789abcdef' });
  assert.deepEqual(parseGitRoute('notes/build'), { repo: 'notes', tab: 'builds' });
  assert.equal(gitHref({ repo: 'notes', tab: 'build', build: 'ab12' }), '#/git/notes/build/ab12');
  assert.equal(gitHref({ repo: 'notes', tab: 'builds' }), '#/git/notes/builds');
});

test('build times and states read plainly', () => {
  assert.equal(fmtBuildTime(45_000), '45 s');
  assert.equal(fmtBuildTime(192_000), '3 min 12 s');
  assert.equal(fmtBuildTime(3_840_000), '1 h 4 min');
  const t0 = '2026-11-18T10:00:00Z';
  assert.equal(took(t0, '2026-11-18T10:02:00Z', new Date()), '2 min');
  assert.equal(took(t0, undefined, new Date('2026-11-18T10:00:30Z')), '30 s');
  assert.equal(took(undefined, undefined, new Date()), '');
  assert.equal(stateText('queued'), 'Waiting to start');
  assert.equal(stateTone('failed'), 'bad');
  assert.ok(isOver('skipped') && !isOver('running'));
});

test('the push setting is one choice of three', () => {
  assert.equal(pushMode({ onPush: false, wake: false }), 'off');
  assert.equal(pushMode({ onPush: true, wake: false }), 'wait');
  assert.equal(pushMode({ onPush: true, wake: true }), 'wake');
  assert.deepEqual(modeArgs('off'), { on_push: 'no', wake: 'no' });
  assert.deepEqual(modeArgs('wait'), { on_push: 'yes', wake: 'no' });
  assert.deepEqual(modeArgs('wake'), { on_push: 'yes', wake: 'yes' });
  assert.equal(scheduleMode({ onPush: false, wake: true, onSchedule: true }), 'wake');
  assert.deepEqual(settingsArgs('off', 'wake'), { on_push: 'no', on_schedule: 'yes', wake: 'yes', tag_from: '' });
  assert.deepEqual(settingsArgs('wait', 'off', ' VERSION '), { on_push: 'yes', on_schedule: 'no', wake: 'no', tag_from: 'VERSION' });
  for (const ok of ['', 'VERSION', 'Cargo.toml', 'crates/app/Cargo.toml']) assert.ok(validTagFrom(ok), ok);
  for (const bad of ['../VERSION', '/etc/passwd', 'a b', '-x']) assert.ok(!validTagFrom(bad), bad);
});

test('copies to GitHub: addresses, hours and words', () => {
  assert.ok(validGitHubURL('https://github.com/me/notes'));
  for (const bad of ['http://github.com/me/notes', 'https://github.com/me', 'https://example.com/me/notes', 'https://github.com/me/notes/x', 'https://token@github.com/me/notes']) {
    assert.ok(!validGitHubURL(bad), bad);
  }
  assert.ok(validHours(1) && validHours(720) && !validHours(0) && !validHours(1.5) && !validHours(721));
  assert.deepEqual(ruleArgs('timer', 6), { mode: 'timer', hours: '6' });
  assert.deepEqual(ruleArgs('green', 6), { mode: 'green', hours: '' });
  assert.match(ruleWords('timer', 6), /every 6 hours/);
  assert.match(ruleWords('always', 0), /whatever its builds say/);
});

test('the pipelines of a .cirrus folder, build first', () => {
  const entries = [
    { name: 'release.yml', type: 'file' }, { name: 'notes.md', type: 'file' }, { name: 'build.yml', type: 'file' },
    { name: 'aur.yml', type: 'file' }, { name: 'old.yml', type: 'folder' }, { name: 'Bad Name.yml', type: 'file' },
  ];
  assert.deepEqual(pipelineNames(entries), ['build', 'aur', 'release']);
  assert.deepEqual(pipelineNames([]), []);
  assert.equal(pipelineFile('release'), '.cirrus/release.yml');
  assert.equal(pipelineFile(''), '.cirrus/build.yml');
});

test('the panel follows a build until its log and kept files are here', () => {
  const at = new Date('2026-01-01T12:00:00Z');
  const b = { state: 'passed', logSize: 10, finished: '2026-01-01T11:59:00Z' } as BuildRun;
  assert.equal(stillChanging({ ...b, state: 'running' }, 10, at), true);
  assert.equal(stillChanging(b, 4, at), true);
  assert.equal(stillChanging(b, 10, at), false);
  const kept = { ...b, artifacts: { files: 2, bytes: 9 } };
  assert.equal(stillChanging(kept, 10, at), true);
  assert.equal(stillChanging({ ...kept, artifactsReady: true }, 10, at), false);
  // Files that never arrive aren't waited on for ever.
  assert.equal(stillChanging({ ...kept, finished: '2026-01-01T11:40:00Z' }, 10, at), false);
});

test('test results and coverage read plainly', () => {
  const t = { total: 42, failed: 0, skipped: 0, seconds: 1 };
  assert.equal(testsLine(t), 'All 42 tests passed');
  assert.equal(testsLine({ ...t, failed: 2, skipped: 1 }), '2 of 41 tests failed, 1 skipped');
  assert.equal(testsLine({ ...t, total: 1 }), '1 test passed');
  assert.equal(testsLine({ ...t, total: 3, skipped: 3 }), 'Every test was skipped (3)');
  assert.equal(testsLine({ ...t, total: 0 }), 'No tests ran');
  assert.equal(percent({ covered: 9999, total: 10000 }), 99.9);
  assert.equal(percent({ covered: 0, total: 0 }), 0);
  assert.equal(coverageMove({ covered: 80, total: 100 }, { builds: 0, coverage: 79, coverageRef: 'main' }), '1 point more than main');
  assert.equal(coverageMove({ covered: 80, total: 100 }, { builds: 0, coverage: 82.5, coverageRef: 'main' }), '2.5 points less than main');
  assert.equal(coverageMove({ covered: 80, total: 100 }, undefined), '');
  assert.deepEqual(failedBefore(0, { builds: 10, failedBefore: [0, 3] }), { text: "New: it didn't fail in the last 10 builds", fresh: true });
  assert.equal(failedBefore(1, { builds: 10, failedBefore: [0, 3] })!.fresh, false);
  assert.equal(failedBefore(0, { builds: 0 }), null);
});

test('a commit shows the worst of its newest builds', () => {
  const run = (id: string, state: string, file?: string) => ({ id, state, file, commit: 'a' }) as BuildRun;
  assert.equal(commitRun([run('3', 'passed'), run('2', 'failed'), run('1', 'passed', 'nightly')], 'a')!.id, '3');
  assert.equal(commitRun([run('3', 'passed'), run('1', 'failed', 'nightly')], 'a')!.id, '1');
  assert.equal(commitRun([run('3', 'passed')], 'b'), undefined);
});

test('an error code is found in a message and linked', () => {
  assert.deepEqual(splitCode("There's no repository called notes (CG-301)"), { before: "There's no repository called notes (", code: 'CG-301', after: ')' });
  assert.deepEqual(splitCode('Pushed to notes: main (refused, CG-201), side'), { before: 'Pushed to notes: main (refused, ', code: 'CG-201', after: '), side' });
  for (const none of ['', 'Saved', 'CG-30', 'CG-3011', 'XCG-301']) assert.deepEqual(splitCode(none), { before: none, code: '', after: '' });
  assert.equal(codeRoute(codeHref('CG-301').slice('#/git/'.length)), 'CG-301');
  assert.equal(codeRoute(codeHref().slice('#/git/'.length)), '');
  assert.equal(codeRoute('-/errors/cg-301'), 'CG-301');
  for (const other of ['', 'notes', 'errors', 'notes/files/main/-/errors']) assert.equal(codeRoute(other), null);
  assert.equal(validRepoName('-'), false);
});

test('codes are grouped by their hundred, and a report names no repository', () => {
  const c = (code: string) => ({ code, kind: 'failed', title: 'T', cause: 'C.', fix: 'F.' });
  assert.deepEqual(grouped([c('CG-101'), c('CG-102'), c('CG-901')]).map((g) => [g.title, g.codes.length]), [['Signing in and tokens', 2], ['The server', 1]]);
  assert.equal(reportText(c('CG-101'), '0.13.0'), 'CG-101: T\nC.\nCirrusUX 0.13.0\n');
});

test('tag names', () => {
  for (const ok of ['v1.0.0', 'app/v1', '1.0-rc.1', 'a@b']) assert.ok(validRefName(ok), ok);
  for (const no of ['', '-x', 'a b', 'a..b', '/a', 'a/', 'a.', 'a.lock', 'a//b', 'a@{b', 'a~1', 'a^', 'a:b', 'a?', 'a*', 'a[', 'a\\b', 'a\nb']) assert.ok(!validRefName(no), no);
  assert.ok(isPrerelease('v1.2.0-rc.1') && !isPrerelease('v1.2.0') && !isPrerelease('app-1.0'));
  assert.equal(nextTag(['v1.9.0', 'v1.10.2', 'nightly', 'v2.0.0-rc.1']), 'v1.10.3');
  assert.equal(nextTag(['1.4', '1.3']), '1.5');
  assert.equal(nextTag(['nightly']), '');
});
