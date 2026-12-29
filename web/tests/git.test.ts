import { test } from 'node:test';
import assert from 'node:assert/strict';
import { gitHref, hookTitle, parseGitRoute, parsePatch, pathTrail, remoteName, validRepoName } from '../src/lib/git/diff.ts';
import { fmtBytes } from '../src/lib/format.ts';
import { fmtBuildTime, isOver, modeArgs, pipelineFile, pipelineNames, pushMode, scheduleMode, settingsArgs, validTagFrom, stateText, stateTone, stillChanging, took, type BuildRun } from '../src/lib/git/builds.ts';
import { commitRun, coverageMove, failedBefore, percent, testsLine } from '../src/lib/git/results.ts';
import { codeHref, codeRoute, grouped, reportText, splitCode } from '../src/lib/git/codes.ts';
import { isPrerelease, nextTag, refNameProblem, validRefName } from '../src/lib/git/tagName.ts';
import { place, pullArg, pullWords, ruleArgs, ruleWords, validHours, validRemoteURL } from '../src/lib/git/mirror.ts';
import { MAX_NOTE, MAX_TITLE, noteProblem, buildsStand, buildsWarning, mergeHow, pipelineRuns, mergeBlock, mergeCommands, mergeWays, settleCommands, openFor, openProblem, pullCounts, standing, titleFrom, type Pull } from '../src/lib/git/pulls.ts';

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
  for (const good of ['https://github.com/me/notes', 'https://example.com/me/notes', 'https://git.example.org:3000/me/notes.git', 'https://codeberg.org/me/group/notes']) {
    assert.ok(validRemoteURL(good), good);
  }
  for (const bad of ['http://github.com/me/notes', 'https://github.com/me', 'http://example.com/me/notes', 'https://github.com/me/notes/x', 'https://token@github.com/me/notes',
    'https://me:pw@example.com/me/notes', 'https://example.com/', 'https://example.com/a/../b', 'https://example.com/a?x=1', 'https://example.com/a#b', 'ssh://example.com/a', 'https://example.com/a//b', 'https://example.com/-x']) {
    assert.ok(!validRemoteURL(bad), bad);
  }
  assert.equal(place('https://github.com/me/notes'), 'GitHub');
  assert.equal(place('https://git.example.org:3000/me/notes'), 'git.example.org:3000');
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

test('pull request addresses round-trip', () => {
  for (const r of [
    { repo: 'notes', tab: 'pulls' },
    { repo: 'notes', tab: 'pull-new' },
    { repo: 'notes', tab: 'pull-new', ref: 'fix/login page' },
    { repo: 'notes', tab: 'pull', pull: 12 },
    { repo: 'notes', tab: 'pull', pull: 12, view: 'commits' },
    { repo: 'notes', tab: 'pull', pull: 12, view: 'changes' },
  ] as const) {
    assert.deepEqual(parseGitRoute(gitHref(r).slice('#/git/'.length)), r);
  }
  assert.equal(gitHref({ repo: 'notes', tab: 'pull-new', ref: 'fix/login' }), '#/git/notes/pulls/new/fix%2Flogin');
  // Anything that isn't a number shows the list, never another page.
  for (const bad of ['notes/pull', 'notes/pull/0', 'notes/pull/x', 'notes/pull/-1', 'notes/pull/1e3', 'notes/pull/12345678901'])
    assert.deepEqual(parseGitRoute(bad), { repo: 'notes', tab: 'pulls' });
  assert.deepEqual(parseGitRoute('notes/pull/3/else'), { repo: 'notes', tab: 'pull', pull: 3 });
});

test('pull request words', () => {
  const pull = (number: number, state: Pull['state'], head: string): Pull =>
    ({ number, state, head, base: 'main', title: 't', body: '', author: '', opened: '', updated: '', baseSha: '', headSha: '' });
  const list = [pull(3, 'open', 'work'), pull(2, 'merged', 'work'), pull(1, 'closed', 'old')];
  assert.deepEqual(pullCounts(list), { open: 1, merged: 1, closed: 1 });
  assert.equal(openFor(list, 'work')?.number, 3);
  assert.equal(openFor(list, 'old'), undefined);

  assert.equal(titleFrom('fix/login-page', [{ subject: 'Fix the login page' }]), 'Fix the login page');
  assert.equal(titleFrom('fix/login-page_v2', [{ subject: 'a' }, { subject: 'b' }]), 'Login page v2');
  assert.equal(titleFrom('work', []), 'Work');

  assert.equal(standing({ ahead: 2, behind: 0 }, 'main', 'work'), 'work has 2 commits that main lacks.');
  assert.equal(standing({ ahead: 1, behind: 1 }, 'main', 'work'), 'work has 1 commit that main lacks. main has 1 commit that work lacks.');
  assert.match(standing({ ahead: 0, behind: 4 }, 'main', 'work'), /nothing new for main/);

  assert.equal(openProblem('Add two', '', 'main', 'work'), '');
  assert.match(openProblem('Add two', '', 'main', 'main'), /different/);
  assert.match(openProblem('  ', '', 'main', 'work'), /title/);
  assert.match(openProblem('x'.repeat(MAX_TITLE + 1), '', 'main', 'work'), /200/);
  assert.match(openProblem('x', 'é'.repeat(40_000), 'main', 'work'), /64 KB/);
  assert.match(openProblem('x', '', 'main', ''), /Pick/);

  assert.equal(mergeCommands({ base: 'main', head: 'work' }, 'homeserver'),
    'git fetch homeserver\ngit checkout main\ngit merge homeserver/work\ngit push homeserver main');
});

test('the ways to merge on offer', () => {
  assert.deepEqual(mergeWays({ clean: true, forward: true, clashes: [] }), ['merge', 'squash', 'forward']);
  assert.deepEqual(mergeWays({ clean: true, forward: false, clashes: [] }), ['merge', 'squash']);
  assert.deepEqual(mergeWays({ clean: false, forward: false, clashes: ['a.txt'] }), []);
  // An old git on the gateway can only move a branch forward.
  assert.deepEqual(mergeWays({ clean: true, forward: true, clashes: [], oldGit: true }), ['forward']);
  assert.deepEqual(mergeWays({ clean: false, forward: false, clashes: [], oldGit: true }), []);

  assert.equal(mergeBlock({ clean: true, forward: false, clashes: [] }, 'main', 'work'), '');
  assert.match(mergeBlock({ clean: false, forward: false, clashes: ['a.txt'] }, 'main', 'work'), /the same file\./);
  assert.match(mergeBlock({ clean: false, forward: false, clashes: ['a', 'b'] }, 'main', 'work'), /the same 2 files/);
  assert.match(mergeBlock({ clean: false, forward: false, clashes: [] }, 'main', 'work'), /share no history/);
  assert.match(mergeBlock({ clean: false, forward: false, clashes: [], oldGit: true }, 'main', 'work'), /2\.38 or newer/);
  assert.equal(mergeBlock({ clean: true, forward: true, clashes: [], oldGit: true }, 'main', 'work'), '');
  assert.equal(settleCommands({ base: 'main', head: 'work' }, 'homeserver').split('\n')[2], 'git merge homeserver/main');
});

test('tag names', () => {
  for (const ok of ['v1.0.0', 'app/v1', '1.0-rc.1', 'a@b']) assert.ok(validRefName(ok), ok);
  for (const no of ['', '-x', 'a b', 'a..b', '/a', 'a/', 'a.', 'a.lock', 'a//b', 'a@{b', 'a~1', 'a^', 'a:b', 'a?', 'a*', 'a[', 'a\\b', 'a\nb', '@', '.a', 'a/.b', 'a.lock/b']) assert.ok(!validRefName(no), no);
  assert.ok(isPrerelease('v1.2.0-rc.1') && !isPrerelease('v1.2.0') && !isPrerelease('app-1.0'));
  assert.equal(nextTag(['v1.9.0', 'v1.10.2', 'nightly', 'v2.0.0-rc.1']), 'v1.10.3');
  assert.equal(nextTag(['1.4', '1.3']), '1.5');
  assert.equal(nextTag(['nightly']), '');
});

test('a pull request reads the builds of a commit', () => {
  const run = (commit: string, state: string, file?: string, tag?: boolean) => ({ commit, state, file, tag });
  const runs = [run('a', 'running'), run('b', 'passed'), run('a', 'failed'), run('a', 'passed', 'nightly'), run('a', 'failed', 'nightly'), run('a', 'failed', undefined, true)];
  // The newest under each pipeline; a tag's builds don't count.
  assert.deepEqual(pipelineRuns(runs, 'a'), [runs[0], runs[3]]);
  assert.equal(buildsStand(pipelineRuns(runs, 'a')), 'running');
  assert.equal(buildsStand(pipelineRuns(runs, 'b')), 'passed');
  assert.equal(buildsStand(pipelineRuns(runs, 'c')), 'none');
  assert.equal(buildsStand([run('a', 'passed'), run('a', 'cancelled', 'x')]), 'failed');
  assert.match(buildsWarning('failed', 'work'), /didn't pass/);
  assert.match(buildsWarning('running', 'work'), /haven't finished/);
  assert.equal(buildsWarning('passed', 'work') + buildsWarning('none', 'work'), '');
  assert.equal(mergeHow('squash'), 'as one squashed commit');
  assert.equal(mergeHow('else'), '');
});

test('a note has a size', () => {
  assert.equal(noteProblem('Checked on the server.'), '');
  assert.equal(noteProblem('x'.repeat(MAX_NOTE)), '');
  assert.match(noteProblem('é'.repeat(MAX_NOTE / 2 + 1)), /8 KB/);
});

test('bring-in times in hours and minutes', () => {
  assert.equal(pullArg({ pullMinutes: 5 }), '5m');
  assert.equal(pullArg({ pull: 6 }), '6');
  assert.equal(pullArg({}), '');
  assert.match(pullWords('5m'), /every 5 minutes/);
  assert.match(pullWords('1'), /every hour\./);
  assert.equal(pullWords(''), '');
});

test('a new branch or tag name is refused with why, before the gateway would', () => {
  const taken = ['main', 'feature/one'];
  assert.equal(refNameProblem('', taken), '');
  assert.equal(refNameProblem('fix-typo', taken), '');
  assert.equal(refNameProblem('feature/two', taken), '');
  assert.match(refNameProblem('HEAD', taken), /HEAD/);
  assert.match(refNameProblem('a b', taken), /doesn't allow/);
  assert.match(refNameProblem('main', taken), /already/);
  // git keeps feature/one as a file inside feature, so neither name can be a branch beside it.
  assert.equal(refNameProblem('feature', taken), "The name can't be used while feature/one exists.");
  assert.equal(refNameProblem('feature/one/sub', taken), "The name can't be used while feature/one exists.");
});

test("the remote in the commands the panel gives is a name git takes, whatever the server is called", () => {
  assert.equal(remoteName('homeserver'), 'homeserver');
  assert.equal(remoteName('Audit Box'), 'audit-box');
  assert.equal(remoteName("  Sam's NAS! "), 'sam-s-nas');
  assert.equal(remoteName('a..b'), 'a.b');
  for (const odd of ['', '---', '家', 'x.lock', 'n'.repeat(41)]) assert.equal(remoteName(odd), 'cirrus', odd);
  assert.equal(mergeCommands({ base: 'main', head: 'work' }, remoteName('Audit Box')).split('\n')[0], 'git fetch audit-box');
});

test('webhooks on one host can be told apart', () => {
  const list = [{ id: 'a', host: 'h:1' }, { id: 'b', host: 'h:1', name: 'Chat' }, { id: 'c', host: 'h:1' }, { id: 'd', host: 'other' }];
  assert.deepEqual(list.map((h) => hookTitle(h, list)), ['h:1 (1)', 'Chat', 'h:1 (2)', 'other']);
});
