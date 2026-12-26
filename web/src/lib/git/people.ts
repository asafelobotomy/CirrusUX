// The commit calendar and the figures drawn from it. Days are "YYYY-MM-DD"
// strings, as the gateway counts them. No imports, so the unit tests run it.

/** Commits on a day: everyone's, then yours. */
export type Days = Record<string, [number, number]>;
export interface GitActivity {
  me: { name: string; emails: string[] };
  days: Days;
  repos: { name: string; all: number; mine: number; weeks: number[] }[];
  emails: { email: string; name: string; commits: number; last: string; mine: boolean }[];
  recent: RecentCommit[];
  recentMine: RecentCommit[];
  first?: string;
}
export interface RecentCommit { repo: string; ref: string; sha: string; parents: string[]; author: string; email: string; time: string; subject: string }

const DAY = 86_400_000;
const at = (day: string) => Date.parse(day + 'T00:00:00Z');
const key = (ms: number) => new Date(ms).toISOString().slice(0, 10);
export const addDays = (day: string, n: number): string => key(at(day) + n * DAY);

/** A moment's day in a time zone, as the calendar's keys are written. */
export const dayIn = (d: Date, tz: string): string => {
  const p = new Intl.DateTimeFormat('en-CA', { timeZone: tz, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(d);
  const get = (t: string) => p.find((x) => x.type === t)?.value ?? '';
  return `${get('year')}-${get('month')}-${get('day')}`;
};

export interface Cell { day: string; n: number; level: 0 | 1 | 2 | 3 | 4 }
export interface Week { cells: (Cell | null)[]; /** Set on the first week that holds a month's 1st. */ month?: string }

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

const pick = (days: Days, day: string, mine: boolean) => days[day]?.[mine ? 1 : 0] ?? 0;

/** The span a calendar covers: the last year up to today, or a calendar year. */
export function span(today: string, year?: number): { from: string; to: string } {
  if (!year) return { from: addDays(today, -364), to: today };
  const end = `${year}-12-31`;
  return { from: `${year}-01-01`, to: end < today ? end : today };
}

/** Weeks from Monday to Sunday, days outside the span left empty. */
export function calendar(days: Days, from: string, to: string, mine: boolean): Week[] {
  const counts: number[] = [];
  for (let d = from; d <= to; d = addDays(d, 1)) counts.push(pick(days, d, mine));
  // Levels follow the busy days here, so one huge day doesn't flatten the rest.
  const busy = counts.filter((n) => n > 0).sort((a, b) => a - b);
  const cut = (q: number) => busy[Math.min(busy.length - 1, Math.floor(busy.length * q))] ?? 1;
  const [a, b, c] = [cut(0.25), cut(0.5), cut(0.8)];
  const level = (n: number): Cell['level'] => (n === 0 ? 0 : n > c ? 4 : n > b ? 3 : n > a ? 2 : 1);
  const lead = (new Date(at(from)).getUTCDay() + 6) % 7;
  const weeks: Week[] = [];
  for (let start = addDays(from, -lead); start <= to; start = addDays(start, 7)) {
    const w: Week = { cells: [] };
    for (let i = 0; i < 7; i++) {
      const day = addDays(start, i);
      if (day < from || day > to) { w.cells.push(null); continue; }
      const n = pick(days, day, mine);
      w.cells.push({ day, n, level: level(n) });
      if (day.endsWith('-01') || (day === from && Number(day.slice(8)) <= 14)) w.month = MONTHS[Number(day.slice(5, 7)) - 1].slice(0, 3);
    }
    weeks.push(w);
  }
  return weeks;
}

export interface Figures {
  total: number;
  /** This calendar year so far. */
  year: number;
  /** Days in a row up to today, or up to yesterday while today has none yet. */
  run: number;
  longest: number;
  /** The weekday with the most commits; '' with none. */
  weekday: string;
  /** The last seven days. */
  week: number;
  month: { name: string; n: number } | null;
  /** The longest stretch of whole weeks without a commit, once there was a first one. */
  quiet: { weeks: number; month: string } | null;
}

/** The figures beside a calendar, over the same span (year: over its own year). */
export function figures(days: Days, from: string, to: string, today: string, mine: boolean): Figures {
  const f: Figures = { total: 0, year: 0, run: 0, longest: 0, weekday: '', week: 0, month: null, quiet: null };
  const byWeekday = Array<number>(7).fill(0);
  const byMonth = new Map<string, number>();
  let streak = 0, gap = 0, gapStart = '', seen = false, bestGap = 0, bestStart = '';
  for (let d = from; d <= to; d = addDays(d, 1)) {
    const n = pick(days, d, mine);
    if (n) {
      f.total += n;
      byWeekday[new Date(at(d)).getUTCDay()] += n;
      byMonth.set(d.slice(0, 7), (byMonth.get(d.slice(0, 7)) ?? 0) + n);
      f.longest = Math.max(f.longest, ++streak);
      if (seen && gap > bestGap) [bestGap, bestStart] = [gap, gapStart];
      seen = true;
      gap = 0;
    } else {
      streak = 0;
      if (!gap++) gapStart = d;
    }
  }
  const year = today.slice(0, 4);
  for (const [d, v] of Object.entries(days)) if (d.startsWith(year)) f.year += v[mine ? 1 : 0];
  for (let i = 0; i < 7; i++) f.week += pick(days, addDays(today, -i), mine);
  let d = pick(days, today, mine) ? today : addDays(today, -1);
  while (pick(days, d, mine)) { f.run++; d = addDays(d, -1); }
  f.longest = Math.max(f.longest, f.run);
  if (f.total) f.weekday = WEEKDAYS[byWeekday.indexOf(Math.max(...byWeekday))];
  for (const [m, n] of byMonth) if (!f.month || n > f.month.n) f.month = { name: MONTHS[Number(m.slice(5)) - 1], n };
  if (bestGap >= 14) f.quiet = { weeks: Math.floor(bestGap / 7), month: MONTHS[Number(addDays(bestStart, Math.floor(bestGap / 2)).slice(5, 7)) - 1] };
  return f;
}

/** The years with commits, newest first. */
export const years = (days: Days, mine: boolean): number[] =>
  [...new Set(Object.entries(days).filter(([, v]) => v[mine ? 1 : 0]).map(([d]) => Number(d.slice(0, 4))))].sort((a, b) => b - a);

const WORDS = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine'];
/** A count to open a sentence with: "Three repositories", "12 repositories", "No repositories". */
export const countWords = (n: number, one: string, many = one + 's'): string => `${WORDS[n] ?? n} ${n === 1 ? one : many}`;
export const plural = (n: number, one: string, many = one + 's'): string => `${n.toLocaleString('en-GB')} ${n === 1 ? one : many}`;
