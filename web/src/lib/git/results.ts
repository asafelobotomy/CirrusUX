// Pure helpers for what a build's tests and coverage say. Only types are
// imported, so the unit tests run them.
import type { BuildRun } from './builds';

export interface TestCase { suite?: string; name: string; seconds?: number; message?: string }
export interface TestSummary { total: number; failed: number; skipped: number; seconds: number; /** The first 50 failed; absent in lists. */ failures?: TestCase[]; slowest?: TestCase[] }
export interface Coverage { covered: number; total: number; min?: number }
export interface Reports { tests?: TestSummary; coverage?: Coverage; problem?: string }
/** This build beside earlier ones of its pipeline. */
export interface Comparison { builds: number; failedBefore?: number[]; coverage?: number; coverageRef?: string }

const n = (x: number): string => x.toLocaleString('en-GB');

/** "All 41 tests passed", "2 of 41 tests failed", with the skipped ones. */
export function testsLine(t: TestSummary): string {
  const ran = t.total - t.skipped;
  const word = ran === 1 ? 'test' : 'tests';
  const skipped = t.skipped ? `, ${n(t.skipped)} skipped` : '';
  if (!t.total) return 'No tests ran';
  if (!ran) return `Every test was skipped (${n(t.skipped)})`;
  if (t.failed) return `${n(t.failed)} of ${n(ran)} ${word} failed${skipped}`;
  return (ran === 1 ? '1 test passed' : `All ${n(ran)} tests passed`) + skipped;
}

/** A share in percent, cut to one decimal: 99.96 isn't 100. */
export const percent = (c: Coverage): number => (c.total ? Math.floor((c.covered * 1000) / c.total) / 10 : 0);

/** How coverage moved: "1.2 points more than main", or '' with nothing to compare. */
export function coverageMove(c: Coverage, cmp: Comparison | undefined): string {
  if (cmp?.coverage === undefined || !c.total) return '';
  const d = Math.round(((100 * c.covered) / c.total - cmp.coverage) * 10) / 10;
  const than = cmp.coverageRef ?? 'before';
  return d === 0 ? `the same as ${than}` : `${Math.abs(d)} ${Math.abs(d) === 1 ? 'point' : 'points'} ${d > 0 ? 'more' : 'less'} than ${than}`;
}

/** Whether a failed test is new, in words; '' with no earlier builds. */
export function failedBefore(i: number, cmp: Comparison | undefined): { text: string; fresh: boolean } | null {
  if (!cmp?.builds) return null;
  const k = cmp.failedBefore?.[i] ?? 0;
  const of = cmp.builds === 1 ? 'the build before' : `the last ${cmp.builds} builds`;
  if (!k) return { text: `New: it didn't fail in ${of}`, fresh: true };
  return { text: cmp.builds === 1 ? 'Failed in the build before too' : `Failed in ${k} of ${of} too`, fresh: false };
}

const RANK: Record<BuildRun['state'], number> = { failed: 4, running: 3, queued: 2, cancelled: 1, passed: 0 };

/** The build that speaks for a commit: of the newest under each pipeline, the one most worth knowing about. runs are newest first. */
export function commitRun(runs: BuildRun[], sha: string): BuildRun | undefined {
  const newest = new Map<string, BuildRun>();
  for (const r of runs) {
    const key = `${r.tag ? 'tag' : ''}/${r.file ?? ''}`;
    if (r.commit === sha && !newest.has(key)) newest.set(key, r);
  }
  return [...newest.values()].sort((a, b) => RANK[b.state] - RANK[a.state])[0];
}
