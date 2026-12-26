// Turning the week's samples (gateway's usage history) into lines to draw.
export interface Sample { t: number; c?: number; m: number; i?: number; o?: number; h?: number }
export interface Point { t: number; v: number }

/** A longer pause than this is a gap: the server slept, or sent nothing. */
export const GAP = 20 * 60;

/** One figure over time, without the samples that lack it. */
export function points(list: Sample[], pick: (s: Sample) => number | undefined, from: number): Point[] {
  const out: Point[] = [];
  for (const s of list) {
    const v = pick(s);
    if (s.t >= from && v !== undefined) out.push({ t: s.t, v });
  }
  return out;
}

/** Points in stretches without a gap, each drawn as a line of its own. */
export function stretches(list: Point[]): Point[][] {
  const out: Point[][] = [];
  for (const p of list) {
    const last = out.at(-1)?.at(-1);
    if (!last || p.t - last.t > GAP) out.push([p]);
    else out.at(-1)!.push(p);
  }
  return out;
}

/** A round number at or above v for the top of an axis: 1, 2 or 5 and noughts. */
export function niceTop(v: number): number {
  if (v <= 0) return 1;
  const unit = 10 ** Math.floor(Math.log10(v));
  return [1, 2, 5, 10].map((n) => n * unit).find((n) => n >= v)!;
}

/** The point nearest a time, or null when none is within a gap's length. */
export function nearest(list: Point[], t: number): Point | null {
  let best: Point | null = null;
  for (const p of list) if (!best || Math.abs(p.t - t) < Math.abs(best.t - t)) best = p;
  return best && Math.abs(best.t - t) <= GAP ? best : null;
}
