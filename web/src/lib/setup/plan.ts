// What the wizard's answers change, compared with how things are now: the
// Review step's lines, and the plan the gateway gets.
import type { Answers, HostSetup, Schedule, SetupView } from './types';

export interface Line { text: string; change: boolean }

/** The optional pages as the wizard offers them. */
export const FEATURES: { id: string; pages: string[]; label: string; hint: string; icon: string }[] = [
  { id: 'git', pages: ['git'], label: 'Git hosting', hint: 'Keep your repositories here.', icon: 'GitBranch' },
  { id: 'builds', pages: ['builds'], label: 'Builds', hint: 'Build and test your repositories.', icon: 'Hammer' },
  { id: 'accounts', pages: ['accounts'], label: 'Accounts and File transfer', hint: 'Logins for SSH, SFTP and FTPS.', icon: 'ArrowLeftRight' },
  { id: 'files', pages: ['files'], label: 'File manager', hint: 'Your files in the panel.', icon: 'Folder' },
  { id: 'terminal', pages: ['terminal'], label: 'Terminal', hint: 'A server shell in the browser.', icon: 'SquareTerminal' },
  { id: 'network', pages: ['network'], label: 'Network changes', hint: 'Change DNS and Tailscale here.', icon: 'Network' },
];

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const samePages = (a: string[], b: string[]) => same([...a].sort(), [...b].sort());

function tidy(s: Schedule): Schedule {
  const times = [...s.times].sort();
  if (s.every === 'week') return { every: 'week', days: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].filter((d) => s.days?.includes(d)), times };
  return s.every === 'month' ? { every: 'month', day: s.day ?? 1, times } : { every: 'day', times };
}

/** How everything is now: what the wizard starts from. */
export function current(v: SetupView): Answers {
  const h = v.server;
  return {
    name: v.panel.name, updateCheck: v.panel.updateCheck, assistant: v.panel.assistant,
    sleep: h?.sleep ?? 0, backup: h?.backup ? tidy(h.backup) : null, keep: h?.keep ?? 7, scan: h?.scan ?? '',
    pages: [...v.pages.on], apps: [],
  };
}

/** Only the answers that differ from how things are, for "finish later". */
export function toDraft(a: Answers, v: SetupView): Partial<Answers> {
  const now = current(v);
  return Object.fromEntries(Object.entries(a).filter(([k, x]) => !same(x, now[k as keyof Answers]))) as Partial<Answers>;
}

/** The kept answers over how things are now. A key of the wrong kind is dropped. */
export function fromDraft(d: unknown, v: SetupView): Answers {
  const now = current(v);
  if (!d || typeof d !== 'object') return now;
  for (const [k, x] of Object.entries(d)) {
    const was = now[k as keyof Answers];
    if (was === undefined) continue;
    if (k === 'backup' ? validSchedule(x) : typeof x === typeof was && Array.isArray(x) === Array.isArray(was)) Object.assign(now, { [k]: x });
  }
  // A page that can't be switched on any more would only be refused later.
  now.pages = now.pages.filter((p) => v.pages.on.includes(p) || v.pages.can.includes(p));
  return now;
}

const validSchedule = (x: unknown): boolean => !!x && typeof x === 'object' && 'every' in x && 'times' in x && Array.isArray(x.times);

/** Switches a feature, with what it needs or what needs it. */
export function withFeature(pages: string[], id: string, on: boolean): string[] {
  const f = FEATURES.find((x) => x.id === id)!;
  const out = new Set(pages);
  for (const p of f.pages) on ? out.add(p) : out.delete(p);
  if (id === 'builds' && on) out.add('git');
  if (id === 'git' && !on) out.delete('builds');
  return [...out];
}

export const featureOn = (pages: string[], id: string): boolean => FEATURES.find((x) => x.id === id)!.pages.every((p) => pages.includes(p));

/** Why a feature can't be switched on now, or nothing. */
export function featureBlocked(v: SetupView, id: string): '' | 'closed' | 'apps' {
  const f = FEATURES.find((x) => x.id === id)!;
  const need = id === 'builds' ? ['git', 'builds'] : f.pages;
  if (need.every((p) => v.pages.on.includes(p) || v.pages.can.includes(p))) return '';
  return id === 'builds' && v.server && !v.server.apps ? 'apps' : 'closed';
}

/** The plan's host part (hostsetup.Settings): only what changes. */
export function hostChanges(a: Answers, v: SetupView): Record<string, unknown> {
  const now = current(v), h = v.server, out: Record<string, unknown> = {};
  if (h?.sleeps && a.sleep !== now.sleep) out.sleep = a.sleep;
  if (h?.backups && a.backup && !same(tidy(a.backup), now.backup)) out.backup = tidy(a.backup);
  if (h?.backups && a.keep !== now.keep) out.keep = a.keep;
  if (h?.scans && a.scan !== now.scan) out.scan = a.scan;
  if (!samePages(a.pages, now.pages)) out.pages = [...a.pages].sort();
  return out;
}

/** The plan's panel part (PanelSettings): only what changes. */
export function panelChanges(a: Answers, v: SetupView): Record<string, string> {
  const out: Record<string, string> = {};
  if (a.name.trim() !== v.panel.name) out.name = a.name.trim();
  if (a.updateCheck !== v.panel.updateCheck) out.updateCheck = a.updateCheck ? 'daily' : 'off';
  if (a.assistant !== v.panel.assistant) out.assistant = a.assistant;
  return out;
}

/** What is wrong with the server's name, or nothing. */
export const nameError = (name: string): string =>
  /^[\p{L}\p{N}][\p{L}\p{N} ._'-]{0,39}$/u.test(name.trim()) ? '' : "Start with a letter or digit. Up to 40 letters, digits, spaces and . _ ' -";

export const assistantText = { off: 'stays off', summaries: 'sees summaries only', logs: 'sees summaries, and log lines you select' };

/** The Your sign-in line of the Review step: what there is, not what the step offers. */
export function signinLine(my: { account: boolean; password: boolean; twoStep: boolean } | null, local: boolean): string {
  if (!my) return 'Saved as you went';
  if (!my.account) return local ? 'No account of your own yet: you sign in with the home network password' : 'No account of your own: you sign in through the service in front of the panel';
  const have = ['Account', ...(my.password ? ['password'] : []), ...(my.twoStep ? ['codes'] : [])];
  return `${listed(have)}: already saved`;
}

/** What the Server step covers on this server, e.g. "Sleep, backups and checks". */
export function serverTopics(h: HostSetup | null, last: string): string {
  const s = listed([...(!h || h.sleeps ? ['sleep'] : []), ...(!h || h.backups ? ['backups'] : []), last]);
  return s[0].toUpperCase() + s.slice(1);
}

/** The Server group of the Review step. */
export function serverLines(a: Answers, v: SetupView, when: (s: Schedule) => string): Line[] {
  const h = v.server, host = hostChanges(a, v), panel = panelChanges(a, v), out: Line[] = [];
  if (h?.sleeps) out.push({ text: a.sleep ? `Sleep after ${a.sleep === 60 ? '1 hour' : `${a.sleep} minutes`}` : 'Never sleep', change: 'sleep' in host });
  if (h?.backups) {
    out.push({ text: `Back up ${a.backup ? when(a.backup) : 'on the schedule set in the terminal'}`, change: 'backup' in host });
    out.push({ text: a.keep ? `Keep ${a.keep} backups` : 'Keep every backup', change: 'keep' in host });
  }
  if (h?.scans) out.push({ text: { weekly: 'Scan for viruses weekly', monthly: 'Scan for viruses monthly', off: 'Scan for viruses only when you ask' }[a.scan] ?? 'Scan for viruses as set in the terminal', change: 'scan' in host });
  out.push({ text: a.updateCheck ? 'Check for a new CirrusUX once a day' : 'Check for a new CirrusUX only when you ask', change: 'updateCheck' in panel });
  if ('name' in panel) out.push({ text: `Call it ${a.name.trim()} across the panel`, change: true });
  return out;
}

/** The Pages and apps group of the Review step. */
export function pageLines(a: Answers, v: SetupView, apps: { name: string; tag: string; https?: boolean }[]): Line[] {
  const is = FEATURES.filter((f) => featureOn(a.pages, f.id)), was = FEATURES.filter((f) => featureOn(v.pages.on, f.id));
  const names = (l: typeof FEATURES) => l.flatMap((f) => f.label.split(' and '));
  const verb = (l: typeof FEATURES) => (names(l).length === 1 && l[0].id !== 'builds' ? 'stays' : 'stay');
  const on = is.filter((f) => !was.includes(f)), off = was.filter((f) => !is.includes(f)), kept = is.filter((f) => was.includes(f));
  const never = FEATURES.filter((f) => !is.includes(f) && !was.includes(f));
  const out: Line[] = [];
  if (on.length) out.push({ text: `Turn on ${listed(names(on))}`, change: true });
  if (off.length) out.push({ text: `Turn off ${listed(names(off))}`, change: true });
  if (kept.length) out.push({ text: `${listed(names(kept))} ${verb(kept)} on`, change: false });
  for (const x of apps) out.push({ text: `Install ${x.name} ${x.tag}${x.https ? ', with an HTTPS address on your tailnet' : ''}`, change: true });
  if (never.length) out.push({ text: `${listed(names(never))} ${verb(never)} off`, change: false });
  return out;
}

// ---- backup schedules in words ----

export const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
export const DAY_NAMES = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
export const MAX_TIMES = 6;

/** "a, b and c" */
export function listed(items: string[]): string {
  return items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`;
}

/** 03:30 as this person reads times. */
export function clockText(hm: string, twelve: boolean): string {
  if (!twelve) return hm;
  const [h, m] = hm.split(':');
  return `${Number(h) % 12 || 12}:${m} ${Number(h) < 12 ? 'am' : 'pm'}`;
}

export function ordinal(n: number): string {
  const tens = n % 100;
  const end = tens > 10 && tens < 14 ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th');
  return `${n}${end}`;
}

/** What is wrong with a schedule, or nothing. */
export function scheduleError(s: Schedule): string {
  if (s.every === 'week' && !s.days?.length) return 'Choose at least one day.';
  if (!s.times.length) return 'Add a time.';
  if (s.times.some((t) => !/^([01]\d|2[0-3]):[0-5]\d$/.test(t))) return 'Fill in every time.';
  if (new Set(s.times).size !== s.times.length) return 'Each time only once.';
  return '';
}

/** "Mon, Wed and Fri at 03:30" */
export function scheduleText(s: Schedule, twelve = false): string {
  const at = ` at ${listed([...s.times].sort().map((t) => clockText(t, twelve)))}`;
  if (s.every === 'month') return `on the ${ordinal(s.day ?? 1)} of each month${at}`;
  const days = DAYS.filter((d) => s.days?.includes(d));
  if (s.every === 'day' || days.length === 7) return `every day${at}`;
  return `${days.length === 1 ? `every ${DAY_NAMES[DAYS.indexOf(days[0])]}` : listed(days)}${at}`;
}

/** "4 times a week" */
export function howOften(s: Schedule): string {
  const n = s.times.length * (s.every === 'week' ? (s.days?.length ?? 0) : 1);
  return `${n === 1 ? 'once' : n === 2 ? 'twice' : `${n} times`} a ${s.every}`;
}

/** The next run after local, which holds the server's own wall clock in its UTC fields. */
export function nextRun(s: Schedule, local: Date, twelve = false): string {
  if (scheduleError(s)) return '';
  const now = `${String(local.getUTCHours()).padStart(2, '0')}:${String(local.getUTCMinutes()).padStart(2, '0')}`;
  const times = [...s.times].sort();
  for (let ahead = 0; ahead <= 62; ahead++) {
    const d = new Date(local.getTime() + ahead * 86400_000);
    const weekday = (d.getUTCDay() + 6) % 7;
    if (s.every === 'week' && !s.days!.includes(DAYS[weekday])) continue;
    if (s.every === 'month' && d.getUTCDate() !== (s.day ?? 1)) continue;
    const t = ahead ? times[0] : times.find((x) => x > now);
    if (!t) continue;
    const month = d.toLocaleString('en-GB', { month: 'long', timeZone: 'UTC' });
    const day = ahead === 0 ? 'today' : ahead === 1 ? 'tomorrow' : ahead < 7 ? DAY_NAMES[weekday] : `${d.getUTCDate()} ${month}`;
    return `${day} at ${clockText(t, twelve)}`;
  }
  return '';
}

/** The wall clock in tz at d, held in UTC fields. */
export function wallClock(d: Date, tz: string): Date {
  let p: Record<string, string>;
  const parts = (timeZone: string) =>
    Object.fromEntries(new Intl.DateTimeFormat('en-GB', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(d).map((x) => [x.type, x.value]));
  try {
    p = parts(tz);
  } catch {
    p = parts('UTC');
  }
  return new Date(Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute));
}
