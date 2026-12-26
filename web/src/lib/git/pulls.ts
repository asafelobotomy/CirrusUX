// Pull requests (docs/GIT.md): their shape and the words the pages use.
// Only types are imported, so the unit tests run these directly.
import type { Commit, FileDiff } from './api';

export type PullState = 'open' | 'merged' | 'closed';
export interface PullEvent { at: string; who?: string; kind: string; text: string }
export interface Pull {
  number: number;
  title: string;
  body: string;
  /** base: the branch it goes into. head: the branch it brings. */
  base: string;
  head: string;
  state: PullState;
  author: string;
  opened: string;
  updated: string;
  closed?: string;
  baseSha: string;
  headSha: string;
  mergedSha?: string;
  /** How it was merged from the panel; absent when the merge arrived by a push. */
  method?: MergeMethod;
  /** Set while a merge waits for the builds of what it would land as. */
  wait?: PullWait;
  notes?: PullNote[];
  events?: PullEvent[];
}
export interface PullNote { id: number; at: string; who?: string; body: string }
export const MAX_NOTE = 8 * 1024;
/** Why a note can't be added as it stands, or ''. */
export const noteProblem = (body: string): string => (new TextEncoder().encode(body.trim()).length > MAX_NOTE ? 'A note can be up to 8 KB of text.' : '');
/** A merge that waits: sha is the commit that lands once its builds pass. */
export interface PullWait { method: MergeMethod; who?: string; sha: string; baseSha: string; headSha: string; since: string }
export type MergeMethod = 'merge' | 'squash' | 'forward';
/** Whether an open pull request can be merged: clean, or the files that clash (none: no shared history). */
export interface MergeCheck { clean: boolean; forward: boolean; clashes: string[]; oldGit?: boolean }
/** What one branch has that another lacks. */
export interface Comparison {
  base: string;
  head: string;
  mergeBase: string;
  ahead: number;
  behind: number;
  commits: Commit[];
  files: FileDiff[];
  truncated: boolean;
}
/** canWait: builds are on, so a merge can wait for them. mustWait: its target only takes commits that passed. */
export interface PullDetail extends Pull { changes: Comparison; merge?: MergeCheck; canWait?: boolean; mustWait?: boolean }

export const STATE_WORD: Record<PullState, string> = { open: 'Open', merged: 'Merged', closed: 'Closed' };
export const STATE_TONE = { open: 'ok', merged: 'accent', closed: 'neutral' } as const;

export const MAX_TITLE = 200;
export const MAX_BODY = 64 * 1024;

export function pullCounts(list: Pull[]): Record<PullState, number> {
  const n = { open: 0, merged: 0, closed: 0 };
  for (const p of list) n[p.state]++;
  return n;
}

/** The open pull request that brings a branch somewhere, if there is one. */
export const openFor = (list: Pull[], head: string): Pull | undefined => list.find((p) => p.state === 'open' && p.head === head);

/** A title to start from: the one commit's subject, or the branch's name in words. */
export function titleFrom(head: string, commits: { subject: string }[]): string {
  if (commits.length === 1) return commits[0].subject.slice(0, MAX_TITLE);
  const words = (head.split('/').pop() ?? head).replace(/[-_.]+/g, ' ').trim();
  return (words.charAt(0).toUpperCase() + words.slice(1)).slice(0, MAX_TITLE);
}

const n = (count: number, one: string, many = one + 's') => `${count.toLocaleString('en-GB')} ${count === 1 ? one : many}`;

/** "2 commits that main lacks. main has 1 commit that work lacks." */
export function standing(c: Pick<Comparison, 'ahead' | 'behind'>, base: string, head: string): string {
  if (c.ahead === 0) return `${head} has no commits that ${base} lacks, so there is nothing to merge.`;
  const first = `${head} has ${n(c.ahead, 'commit')} that ${base} lacks.`;
  return c.behind === 0 ? first : `${first} ${base} has ${n(c.behind, 'commit')} that ${head} lacks.`;
}

/** Why a pull request can't be opened from what was typed, or ''. */
export function openProblem(title: string, body: string, base: string, head: string): string {
  if (!head || !base) return 'Pick the two branches.';
  if (head === base) return 'Pick two different branches.';
  if (!title.trim()) return 'Give it a title.';
  if ([...title.trim()].length > MAX_TITLE) return `A title can be up to ${MAX_TITLE} characters.`;
  if (new TextEncoder().encode(body).length > MAX_BODY) return 'The description is too long: keep it under 64 KB.';
  return '';
}

/** The commands that merge it on a computer; pushing the result marks it merged here. */
export const mergeCommands = (p: Pick<Pull, 'base' | 'head'>, remote: string): string =>
  [`git fetch ${remote}`, `git checkout ${p.base}`, `git merge ${remote}/${p.head}`, `git push ${remote} ${p.base}`].join('\n');

export const MERGE_WAYS: { value: MergeMethod; label: string; lands: string }[] = [
  { value: 'merge', label: 'Merge commit', lands: "The branch's commits, plus one commit that joins them." },
  { value: 'squash', label: 'Squash', lands: 'One new commit that holds all the changes.' },
  { value: 'forward', label: 'Move forward', lands: "The branch's own commits and nothing new." },
];

/** The ways on offer: moving forward only while the target has nothing new, and only that on an old git. */
export function mergeWays(c: MergeCheck): MergeMethod[] {
  if (!c.clean && !c.oldGit) return [];
  return MERGE_WAYS.map((w) => w.value).filter((w) => (w === 'forward' ? c.forward : !c.oldGit));
}

/** Why it can't be merged here as it stands, or ''. */
export function mergeBlock(c: MergeCheck, base: string, head: string): string {
  if (c.oldGit && !c.forward) return `git on the gateway is older than 2.38, so the panel can only move ${base} forward, and ${base} has commits that ${head} lacks.`;
  if (c.clean || c.oldGit) return '';
  if (c.clashes.length === 0) return `${head} and ${base} share no history, so they can't be merged here.`;
  return `${head} and ${base} both changed ${c.clashes.length === 1 ? 'the same file' : `the same ${c.clashes.length} files`}, so one of you has to settle it.`;
}

/** The commands that settle a clash on a computer. */
export const settleCommands = (p: Pick<Pull, 'base' | 'head'>, remote: string): string =>
  [`git fetch ${remote}`, `git checkout ${p.head}`, `git merge ${remote}/${p.base}`, '# fix the files git names, then:', 'git commit', `git push ${remote} ${p.head}`].join('\n');

/** A build as far as a pull request cares. */
interface RunLike { commit: string; state: string; file?: string; tag?: boolean }

/** The newest build of a commit under each pipeline. runs are newest first; a tag's builds don't count. */
export function pipelineRuns<T extends RunLike>(runs: T[], sha: string): T[] {
  const seen = new Set<string>();
  return runs.filter((r) => r.commit === sha && !r.tag && !seen.has(r.file ?? '') && !!seen.add(r.file ?? ''));
}

/** How a commit's builds stand, taken together. */
export function buildsStand(runs: RunLike[]): 'none' | 'running' | 'failed' | 'passed' {
  if (!runs.length) return 'none';
  if (runs.some((r) => r.state === 'failed' || r.state === 'cancelled')) return 'failed';
  return runs.some((r) => r.state !== 'passed') ? 'running' : 'passed';
}

const HOW: Record<MergeMethod, string> = { merge: 'with a merge commit', squash: 'as one squashed commit', forward: 'by moving the branch forward' };
export const mergeHow = (m: string): string => HOW[m as MergeMethod] ?? '';

/** What to say above the merge buttons about the newest commit's builds, or ''. */
export function buildsWarning(stand: ReturnType<typeof buildsStand>, head: string): string {
  if (stand === 'failed') return `The builds of ${head}'s newest commit didn't pass.`;
  if (stand === 'running') return `The builds of ${head}'s newest commit haven't finished.`;
  return '';
}
