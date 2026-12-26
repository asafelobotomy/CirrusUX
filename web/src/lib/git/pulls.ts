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
  events?: PullEvent[];
}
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
export interface PullDetail extends Pull { changes: Comparison }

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
