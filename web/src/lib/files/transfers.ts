// What a list of transfers adds up to.
export interface Transfer {
  at: string; who: string; from?: string; received: boolean; path: string; bytes: number;
  via: 'SFTP' | 'FTPS' | 'Panel'; failed?: boolean; error?: string;
}
export interface Day { start: Date; received: number; sent: number; files: number }

/** The last seven days, oldest first. midnight gives the start of a day in
 *  the panel's time zone. */
export function week(list: Transfer[], now: Date, midnight: (d: Date) => Date): Day[] {
  const today = midnight(now);
  // Noon, so a day of 23 or 25 hours doesn't skip or repeat one.
  const days = Array.from({ length: 7 }, (_, i) => ({ start: midnight(new Date(today.getTime() + 12 * 3600_000 - (6 - i) * 86_400_000)), received: 0, sent: 0, files: 0 }));
  for (const t of list) {
    if (t.failed) continue;
    const at = Date.parse(t.at);
    const d = days.filter((x) => x.start.getTime() <= at).pop();
    if (!d) continue;
    d[t.received ? 'received' : 'sent'] += t.bytes;
    d.files++;
  }
  return days;
}

/** The server's own list and the panel's, newest first. */
export const merged = (...lists: Transfer[][]): Transfer[] => lists.flat().sort((a, b) => Date.parse(b.at) - Date.parse(a.at));

// A cell that starts like a formula is run by some spreadsheets, and file
// names are other people's words.
const cell = (v: string | number): string => {
  let s = String(v);
  if (/^[=+\-@\t\r]/.test(s)) s = "'" + s;
  return `"${s.replace(/"/g, '""')}"`;
};
export const toCSV = (list: Transfer[]): string =>
  [['When', 'Direction', 'Path', 'Bytes', 'Who', 'From', 'How', 'Result'], ...list.map((t) => [t.at, t.received ? 'received' : 'sent', t.path, t.bytes, t.who, t.from ?? '', t.via, t.failed ? t.error || 'failed' : 'done'])]
    .map((r) => r.map(cell).join(',')).join('\r\n') + '\r\n';
