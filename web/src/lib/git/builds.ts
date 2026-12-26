// Pure helpers for builds: their shapes as the gateway sends them, and the
// words and tones the panel shows. No imports, so the unit tests run them.

export type BuildState = 'queued' | 'running' | 'passed' | 'failed' | 'cancelled';
export type StepState = 'waiting' | 'running' | 'passed' | 'failed' | 'cancelled' | 'skipped';

export interface StepStatus {
  name: string;
  image: string;
  state: StepState;
  started?: string;
  finished?: string;
  exit?: number;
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
  /** How publishing it on GitHub went, when its pipeline asks for a release. */
  release?: { url?: string; files?: number; error?: string };
}

export interface BuildSettings { onPush: boolean; wake: boolean; onSchedule?: boolean; tagFrom?: string }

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
