// Pure helpers for builds: their shapes as the gateway sends them, and the
// words and tones the panel shows. No imports, so the unit tests run them.

import type { Comparison, Reports } from './results';

export type BuildState = 'queued' | 'running' | 'passed' | 'failed' | 'cancelled';
export type StepState = 'waiting' | 'running' | 'passed' | 'failed' | 'cancelled' | 'skipped';

export interface StepStatus {
  name: string;
  image: string;
  state: StepState;
  started?: string;
  finished?: string;
  exit?: number;
  /** How many times it ran, when more than once. */
  tries?: number;
}

export interface BuildRun {
  id: string;
  repo: string;
  ref: string;
  commit: string;
  subject: string;
  who: string;
  created: string;
  state: BuildState;
  steps: StepStatus[];
  error?: string;
  started?: string;
  finished?: string;
  logSize: number;
  /** A push started it. */
  auto?: boolean;
  /** The files it kept, and whether the panel has them to download yet. */
  artifacts?: { files: number; bytes: number };
  artifactsReady?: boolean;
  /** The pipeline it ran, when that isn't build (.cirrus/<file>.yml). */
  file?: string;
  /** It built a tag, not a branch. */
  tag?: boolean;
  /** A signed record of what it built can be downloaded. */
  record?: boolean;
  /** How making its release went, when its pipeline asks for one: the release here and the files it got, and its copy on GitHub. */
  release?: { id?: string; kept?: number; url?: string; files?: number; error?: string };
  /** How opening its pull request went, when its pipeline asks for one: the number, or none when nothing changed. */
  pull?: { number?: number; error?: string };
  /** Its test results and coverage; lists have only the counts. */
  reports?: Reports;
  /** How those compare with earlier builds; only on the build's own page. */
  compared?: Comparison;
}

/** A first pipeline for a repository without one (GET .../starter). One that has pipelines gets their names instead. */
export interface Starter { kind: string; file: string; text: string; pipelines?: string[] }

export interface BuildSettings { onPush: boolean; wake: boolean; onSchedule?: boolean; tagFrom?: string; /** The default branch only takes commits that passed. */ require?: boolean }

/** The three choices for building on push, as one setting. */
export type PushMode = 'off' | 'wait' | 'wake';
export const pushMode = (s: BuildSettings): PushMode => (!s.onPush ? 'off' : s.wake ? 'wake' : 'wait');
export const modeArgs = (m: PushMode): { on_push: string; wake: string } => ({ on_push: m === 'off' ? 'no' : 'yes', wake: m === 'wake' ? 'yes' : 'no' });

/** Builds at the times pipelines list, the same three ways. Waking is one setting for both. */
export const scheduleMode = (s: BuildSettings): PushMode => (!s.onSchedule ? 'off' : s.wake ? 'wake' : 'wait');
export const settingsArgs = (push: PushMode, schedule: PushMode, tagFrom = ''): { on_push: string; wake: string; on_schedule: string; tag_from: string } => ({
  on_push: push === 'off' ? 'no' : 'yes',
  on_schedule: schedule === 'off' ? 'no' : 'yes',
  wake: push === 'wake' || schedule === 'wake' ? 'yes' : 'no',
  tag_from: tagFrom.trim(),
});

/** The file a release tag's version is read from: empty for none, or a path in the repository. */
export const validTagFrom = (f: string): boolean =>
  f.trim() === '' || (/^[A-Za-z0-9._][A-Za-z0-9._-]*(\/[A-Za-z0-9._][A-Za-z0-9._-]*){0,7}$/.test(f.trim()) && !f.includes('..') && f.trim().length <= 200);

export interface BuildLog { text: string; next: number }

/** The pipeline file a repository keeps (build.File). */
export const PIPELINE_FILE = '.cirrus/build.yml';

/** The pipelines among the files of a repository's .cirrus folder: build first, then by name. */
export function pipelineNames(entries: { name: string; type: string }[]): string[] {
  const names = entries
    .filter((e) => e.type === 'file' && /^[a-z0-9][a-z0-9_-]{0,39}\.yml$/.test(e.name))
    .map((e) => e.name.slice(0, -4));
  return names.sort((a, b) => (a === 'build' ? -1 : b === 'build' ? 1 : a.localeCompare(b)));
}
export const pipelineFile = (name: string): string => `.cirrus/${name || 'build'}.yml`;

/** Whether the panel should keep asking about a build: it runs, or its files are still on their way (for ten minutes). */
export function stillChanging(b: BuildRun, logAt: number, now: Date): boolean {
  if (!isOver(b.state) || logAt < b.logSize) return true;
  const waiting = !!b.artifacts && !b.artifactsReady;
  return waiting && !!b.finished && now.getTime() - new Date(b.finished).getTime() < 10 * 60_000;
}

export const isOver = (s: BuildState | StepState): boolean =>
  s === 'passed' || s === 'failed' || s === 'cancelled' || s === 'skipped';

const TEXT: Record<BuildState | StepState, string> = {
  queued: 'Waiting to start', running: 'Running', passed: 'Passed', failed: 'Failed',
  cancelled: 'Cancelled', waiting: 'Not started', skipped: 'Skipped',
};
export const stateText = (s: BuildState | StepState): string => TEXT[s] ?? s;

export type Tone = 'ok' | 'bad' | 'info' | 'neutral' | 'warn';
export function stateTone(s: BuildState | StepState): Tone {
  switch (s) {
    case 'passed': return 'ok';
    case 'failed': return 'bad';
    case 'running': return 'info';
    case 'queued': return 'warn';
    default: return 'neutral';
  }
}

/** A length of time in words: "45 s", "3 min 12 s", "1 h 4 min". */
export function fmtBuildTime(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  if (m < 60) return s % 60 ? `${m} min ${s % 60} s` : `${m} min`;
  const h = Math.floor(m / 60);
  return m % 60 ? `${h} h ${m % 60} min` : `${h} h`;
}

/** How long something ran: to its end, or to now while it runs. */
export function took(started: string | undefined, finished: string | undefined, now: Date): string {
  if (!started) return '';
  const end = finished ? new Date(finished) : now;
  return fmtBuildTime(end.getTime() - new Date(started).getTime());
}

/** A build secret as the panel sees it: the name and when it was set, never the value. */
export interface SecretInfo { name: string; updated: string }

/** One pipeline file on a repository's default branch (GET /api/git/pipelines). */
export interface Pipeline {
  repo: string;
  branch: string;
  name: string;
  /** Why the file can't be used. */
  error?: string;
  steps: string[];
  branches?: string[];
  tags?: string[];
  schedule?: string[];
  next?: string;
  release?: boolean;
  settings: BuildSettings;
}

/** What the server lets a build use (the snapshot's buildLimits). */
export interface BuildLimits { memoryMB: number; cpus: number; minutes: number; parallel: number; cacheMB: number; artifactsMB: number; root: boolean }

const DAYS: Record<string, string> = { sun: 'Sundays', mon: 'Mondays', tue: 'Tuesdays', wed: 'Wednesdays', thu: 'Thursdays', fri: 'Fridays', sat: 'Saturdays' };

/** A schedule entry (hourly, daily 03:00, weekly mon 03:00) in words. */
export function scheduleWords(s: string): string {
  const [every, a, b] = s.trim().split(/\s+/);
  if (every === 'hourly') return 'Every hour';
  if (every === 'daily' && a) return `Every day at ${a}`;
  if (every === 'weekly' && b && DAYS[a]) return `${DAYS[a]} at ${b}`;
  return s;
}

/** What starts a pipeline, one sentence each. */
export function startsWords(p: Pipeline): string[] {
  const out: string[] = [];
  const wake = p.settings.wake ? ', waking the server' : ', once the server is awake';
  // A push builds build.yml on every branch, or on those it lists. Any other pipeline only on branches it lists.
  if (p.settings.onPush && (p.name === 'build' || p.branches?.length)) out.push(`On every push${p.branches?.length ? ` to ${p.branches.join(', ')}` : ''}${wake}`);
  if (p.settings.onPush && p.tags?.length) out.push(`When a ${p.tags.join(' or ')} tag is pushed${wake}`);
  if (p.schedule?.length) out.push(p.settings.onSchedule ? p.schedule.map(scheduleWords).join('; ') + wake : 'Scheduled, but switched off');
  return out.length ? out : ['By hand'];
}

/** The middle one of how long passed builds of a pipeline took, in ms; 0 with none. */
export function typical(runs: BuildRun[]): number {
  const t = runs.filter((r) => r.state === 'passed' && r.started && r.finished).map((r) => Date.parse(r.finished!) - Date.parse(r.started!)).sort((a, b) => a - b);
  return t.length ? t[Math.floor(t.length / 2)] : 0;
}

/** The step that failed most among these builds. */
export function worstStep(runs: BuildRun[]): { step: string; n: number } | null {
  const by = new Map<string, number>();
  for (const r of runs) for (const s of r.steps ?? []) if (s.state === 'failed') by.set(s.name, (by.get(s.name) ?? 0) + 1);
  let best: { step: string; n: number } | null = null;
  for (const [step, n] of by) if (!best || n > best.n) best = { step, n };
  return best;
}

/**
 * The step that failed a build, or -1. A step that was allowed to fail
 * (allow_failure) shows as failed too, so the build's own reason, which
 * names its step, decides; without one it is the first failed step.
 */
export function failedStep(b: Pick<BuildRun, 'state' | 'steps' | 'error'>): number {
  const failed = b.steps.map((s, i) => (s.state === 'failed' ? i : -1)).filter((i) => i >= 0);
  if (!failed.length) return -1;
  if (b.state !== 'failed') return failed[0];
  const named = /^Step (\S+?):? /.exec(b.error ?? '')?.[1];
  const byName = failed.find((i) => b.steps[i].name === named);
  return byName ?? (named ? failed[0] : failed.at(-1)!);
}

export interface LogLine { n: number; text: string; tone: '' | 'ok' | 'bad' | 'cmd' }
export interface LogPart { step: number; lines: LogLine[] }

/** The log cut at its step headings; step 0 is what comes before the first. Lines keep the numbers they have in the whole log. */
export function splitLog(log: string): LogPart[] {
  const parts: LogPart[] = [{ step: 0, lines: [] }];
  const all = log.split('\n');
  if (all.at(-1) === '') all.pop();
  all.forEach((text, i) => {
    const m = /^── Step (\d+) of \d+: /.exec(text);
    if (m) parts.push({ step: Number(m[1]), lines: [] });
    else parts.at(-1)!.lines.push({ n: i + 1, text, tone: lineTone(text) });
  });
  for (const p of parts) {
    while (p.lines.length && !p.lines[0].text.trim()) p.lines.shift();
    while (p.lines.length && !p.lines.at(-1)!.text.trim()) p.lines.pop();
  }
  return parts.filter((p) => p.step || p.lines.length);
}

function lineTone(t: string): LogLine['tone'] {
  if (/^\$ /.test(t)) return 'cmd';
  if (/^\s*(✔|✓|PASS\b|ok\s)/.test(t)) return 'ok';
  if (/^\s*(✖|✗|FAIL\b|--- FAIL|not ok\b|error\b|Error:|\w*Error:|fatal:)/.test(t) || /^Step \S+ failed/.test(t)) return 'bad';
  return '';
}

/** The gateway's name for the schedule as the one who started a build. */
const SCHEDULE = 'The schedule';
export const isScheduled = (b: BuildRun): boolean => b.who === SCHEDULE;
export const startedBy = (b: BuildRun): string => (isScheduled(b) ? 'at its set time' : b.auto ? `pushed by ${b.who}` : `started by ${b.who}`);

/** Builds finished on each of the last n days, oldest first. day() names a moment's day. */
export function perDay(runs: BuildRun[], days: string[], day: (d: Date) => string): { day: string; passed: number; failed: number }[] {
  const by = new Map(days.map((d) => [d, { day: d, passed: 0, failed: 0 }]));
  for (const r of runs) {
    const slot = by.get(day(new Date(r.created)));
    if (slot && r.state === 'passed') slot.passed++;
    else if (slot && r.state === 'failed') slot.failed++;
  }
  return [...by.values()];
}
