// Sample builds for demo mode, shaped like the gateway's answers.
import { ApiError } from '../api.svelte';
import { now } from '../time.svelte';
import type { BuildLog, BuildRun, BuildSettings, Pipeline, SecretInfo, Starter } from '../git/builds';

const min = 60_000;
const at = (minsAgo: number) => new Date(now().getTime() - minsAgo * min).toISOString();
const sha = (n: number) => n.toString(16).padStart(8, '0').repeat(5);

function runs(): BuildRun[] {
  return [
    {
      id: 'b000000000000002', repo: 'website', ref: 'redesign', commit: sha(12), subject: 'New colours for the header',
      who: 'you', created: at(42), state: 'failed', started: at(42), finished: at(39), logSize: 0,
      error: 'Step test failed (exit code 1)',
      steps: [
        { name: 'install', image: 'node:24', state: 'passed', started: at(42), finished: at(41), exit: 0 },
        { name: 'test', image: 'node:24', state: 'failed', started: at(41), finished: at(39), exit: 1 },
        { name: 'build', image: 'node:24', state: 'skipped' },
      ],
      reports: {
        tests: { total: 42, failed: 2, skipped: 1, seconds: 8.4, failures: [
          { suite: 'header', name: 'colours meet the contrast check', seconds: 0.2, message: 'expected 3.9 to be at least 4.5\n    at tests/header.test.js:18:12' },
          { suite: 'gallery', name: 'loads the next page of photos', seconds: 5.1, message: 'timed out after 5000 ms' },
        ], slowest: [{ suite: 'gallery', name: 'loads the next page of photos', seconds: 5.1 }, { suite: 'gallery', name: 'shows every photo', seconds: 1.3 }] },
        coverage: { covered: 812, total: 1004, min: 75 },
      },
      compared: { builds: 10, failedBefore: [0, 3], coverage: 82.1, coverageRef: 'main' },
    },
    {
      id: 'b000000000000001', repo: 'website', ref: 'main', commit: sha(11), subject: 'Update the photo gallery',
      who: 'you', created: at(60 * 26), state: 'passed', started: at(60 * 26), finished: at(60 * 26 - 4), logSize: 0,
      steps: [
        { name: 'install', image: 'node:24', state: 'passed', started: at(60 * 26), finished: at(60 * 26 - 1), exit: 0 },
        { name: 'test', image: 'node:24', state: 'passed', started: at(60 * 26 - 1), finished: at(60 * 26 - 3), exit: 0 },
        { name: 'build', image: 'node:24', state: 'passed', started: at(60 * 26 - 3), finished: at(60 * 26 - 4), exit: 0 },
      ],
      artifacts: { files: 1, bytes: 41_200_000 }, artifactsReady: true, record: true,
      reports: { tests: { total: 41, failed: 0, skipped: 1, seconds: 7.9 }, coverage: { covered: 820, total: 999 } },
    },
    ...older,
  ];
}

const running: BuildRun = {
  id: 'b000000000000003', repo: 'website', ref: 'main', commit: sha(13), subject: 'Make the gallery load faster',
  who: 'you', auto: true, created: at(1.4), state: 'running', started: at(1.2), logSize: 0,
  steps: [
    { name: 'install', image: 'node:24', state: 'passed', started: at(1.2), finished: at(0.6), exit: 0 },
    { name: 'test', image: 'node:24', state: 'running', started: at(0.6) },
    { name: 'build', image: 'node:24', state: 'waiting' },
  ],
};

// Days ago, repository, minutes it took, whether it passed, its subject.
const older: BuildRun[] = ([
  [1.6, 'notes', 1, true, 'Add the packing list'], [2.2, 'website', 4, true, 'Tidy the footer'], [4.1, 'website', 4, true, 'Bigger buttons on phones'],
  [6.3, 'notes', 1, true, 'Recipes: fix the bread timings'], [6.8, 'website', 2, true, 'Weekly link check', 'nightly'], [8.2, 'website', 3, false, 'Try a new font'],
  [9.1, 'website', 4, true, 'Go back to the old font'], [9.4, 'website', 4, true, 'Update the photo list'], [11.5, 'notes', 1, true, 'Soup, twice'],
  [13.8, 'website', 2, true, 'Weekly link check', 'nightly'], [40, 'website', 5, true, 'Release 1.0', 'release'],
] as [number, string, number, boolean, string, string?][]).map(([days, repo, mins, ok, subject, file], i) => {
  const from = days * 1440;
  const names = repo === 'notes' ? ['check-links'] : file === 'nightly' ? ['install', 'links'] : ['install', 'test', 'build'];
  return {
    id: `c${i.toString(16).padStart(15, '0')}`, repo, ref: file === 'release' ? 'v1.0' : 'main', tag: file === 'release', commit: sha(20 + i), subject,
    who: file === 'nightly' ? 'The schedule' : 'you', auto: true, file, created: at(from), started: at(from), finished: at(from - mins), state: ok ? 'passed' : 'failed', logSize: 0,
    steps: names.map((name, n) => {
      const bad = !ok && name === 'test';
      const part = mins / names.length;
      return { name, image: 'node:24', state: bad ? 'failed' : !ok && n > 1 ? 'skipped' : 'passed', started: at(from - n * part), finished: at(from - (n + 1) * part), exit: bad ? 1 : 0 };
    }),
  } as BuildRun;
});

export const listAllBuilds = async (): Promise<BuildRun[]> => [running, ...runs()].map(withSize);

export const listPipelines = async (): Promise<{ pipelines: Pipeline[]; secrets: Record<string, string[]> }> => {
  const settings = { onPush: true, wake: false, onSchedule: true };
  return {
    pipelines: [
      { repo: 'notes', branch: 'main', name: 'build', steps: ['check-links'], settings },
      { repo: 'website', branch: 'main', name: 'build', steps: ['install', 'test', 'build'], settings },
      { repo: 'website', branch: 'main', name: 'nightly', steps: ['install', 'links'], schedule: ['weekly mon 04:00'], next: '2026-11-02T04:00:00Z', settings },
      { repo: 'website', branch: 'main', name: 'release', steps: ['install', 'test', 'build', 'pack'], tags: ['v*'], release: true, settings },
    ],
    secrets: { website: ['DEPLOY_TOKEN'] },
  };
};

const LOGS: Record<string, string> = {
  b000000000000003: `Building website at ${sha(13).slice(0, 12)} (main)

── Step 1 of 3: install (node:24) ──
$ npm ci
added 214 packages in 36s

── Step 2 of 3: test (node:24) ──
$ npm test
`,
  b000000000000002: `Building website at ${sha(12).slice(0, 12)} (redesign)

── Step 1 of 3: install (node:24) ──
$ npm ci
added 214 packages in 38s

── Step 2 of 3: test (node:24) ──
$ npm test
✔ gallery shows every photo
✖ header colours meet the contrast check
  expected 3.9 to be at least 4.5
1 of 2 tests failed

Step test failed (exit code 1)
`,
  b000000000000001: `Building website at ${sha(11).slice(0, 12)} (main)

── Step 1 of 3: install (node:24) ──
$ npm ci
added 214 packages in 41s

── Step 2 of 3: test (node:24) ──
$ npm test
✔ gallery shows every photo
✔ header colours meet the contrast check

── Step 3 of 3: build (node:24) ──
$ npm run build
built in 52s
`,
};

export const listBuilds = async (repo: string): Promise<BuildRun[]> => [running, ...runs()].filter((r) => r.repo === repo).map(withSize);

export async function getBuild(id: string): Promise<BuildRun> {
  const r = [running, ...runs()].find((x) => x.id === id);
  if (!r) throw new ApiError(404, 'no such build');
  return withSize(r);
}

export async function getBuildLog(id: string, from: number): Promise<BuildLog> {
  const text = LOGS[id] ?? '';
  return { text: text.slice(from), next: text.length };
}

const withSize = (r: BuildRun): BuildRun => ({ ...r, logSize: (LOGS[r.id] ?? '').length });

export const getBuildSettings = async (_repo: string): Promise<BuildSettings> => ({ onPush: true, wake: false, onSchedule: true });

export const getStarter = async (_repo: string): Promise<Starter> => ({
  kind: 'node', file: '.cirrus/build.yml', text: 'steps:\n  - name: test\n    image: node:24\n    commands:\n      - npm ci\n      - npm test\n',
});

export const listSecrets = async (_repo: string): Promise<SecretInfo[]> => [
  { name: 'DEPLOY_TOKEN', updated: new Date(Date.now() - 3 * 86_400_000).toISOString() },
];
