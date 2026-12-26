// One time zone everywhere: the gateway's (CIRRUS_TZ), labelled with its
// abbreviation (GMT/BST, CET/CEST). Demo mode runs on a fake clock that
// starts at the sample data's time and then ticks in real time, so the data
// and the countdowns agree; live mode switches to the real clock.

const FIXTURE_NOW = Date.parse('2026-11-01T20:40:00Z');
let base = FIXTURE_NOW;
let loadedAt = Date.now();

export const clock = $state({ now: FIXTURE_NOW });

setInterval(() => {
  clock.now = base + (Date.now() - loadedAt);
}, 1000);

/** Live mode: follow the real clock instead of the sample-data clock. */
export function useRealClock(): void {
  base = loadedAt = Date.now();
  clock.now = base;
}

export const now = () => new Date(clock.now);

import { mode } from './api.svelte';
import { settings } from './state/settings.svelte';
import { agoText, fmtDuration } from './timefmt';

// Formatters for the current zone and clock, rebuilt when either changes.
let fmt: ReturnType<typeof makeFormatters> | undefined;

function makeFormatters(timeZone: string, clock: '24' | '12') {
  const hourCycle = clock === '12' ? 'h12' : 'h23';
  return {
    zoneName: timeZone, clock,
    hm: new Intl.DateTimeFormat('en-GB', { timeZone, hour: clock === '12' ? 'numeric' : '2-digit', minute: '2-digit', hourCycle }),
    dayHm: new Intl.DateTimeFormat('en-GB', { timeZone, weekday: 'short', day: 'numeric', month: 'short', hour: clock === '12' ? 'numeric' : '2-digit', minute: '2-digit', hourCycle }),
    dayOnly: new Intl.DateTimeFormat('en-GB', { timeZone, day: 'numeric', month: 'short' }),
    zone: new Intl.DateTimeFormat('en-GB', { timeZone, timeZoneName: 'short' }),
    ymd: new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }),
    offset: new Intl.DateTimeFormat('en-US', { timeZone, timeZoneName: 'longOffset' }),
  };
}

function f() {
  const tz = mode.tz, clock = settings.clock;
  if (fmt?.zoneName !== tz || fmt.clock !== clock) {
    try {
      fmt = makeFormatters(tz, clock);
    } catch {
      fmt = makeFormatters('UTC', clock); // unknown zone name
    }
  }
  return fmt;
}

/** The zone's short name for the given moment: "GMT", "BST", "CET"… */
export function tzLabel(d: Date = now()): string {
  const name = f().zone.formatToParts(d).find((p) => p.type === 'timeZoneName')?.value ?? '';
  // Some ICU builds say "GMT+1" for UK summer time instead of BST.
  if (mode.tz === 'Europe/London') return name === 'GMT+1' || name === 'BST' ? 'BST' : 'GMT';
  return name;
}

/** The zone's offset from UTC at d, in ms. */
function offsetMs(d: Date): number {
  const name = f().offset.formatToParts(d).find((p) => p.type === 'timeZoneName')?.value ?? 'GMT';
  const m = /GMT([+-])(\d{2}):(\d{2})/.exec(name);
  return m ? (m[1] === '-' ? -1 : 1) * (Number(m[2]) * 60 + Number(m[3])) * 60_000 : 0;
}

export const fmtTime = (d: Date) => f().hm.format(d);
export const fmtDayTime = (d: Date) => f().dayHm.format(d);
export const fmtDay = (d: Date) => f().dayOnly.format(d);

export const fmtAgo = (d: Date, from: Date = now()): string => agoText(d, from);
export { fmtDuration };

/** Start of the local day containing d. */
export function localMidnight(d: Date): Date {
  const [y, m, day] = f().ymd.format(d).split('-').map(Number);
  const utc = Date.UTC(y, m - 1, day);
  return new Date(utc - offsetMs(new Date(utc + 12 * 3600_000)));
}

/** Fixture helper: a demo wall-clock time on 1 Nov 2026 (London is on GMT, so UTC = local). */
export const at = (hhmm: string, day = '2026-11-01') => new Date(`${day}T${hhmm}:00Z`);
