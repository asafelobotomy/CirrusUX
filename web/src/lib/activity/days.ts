// Changes grouped by day, and written out as a text file. No imports, so
// the unit tests run it.

interface Change { at: Date; who: string; what: string; undo?: string; result?: string }

/** Groups changes, newest first, by the day `midnight` puts them in. */
export function byDay<T extends Change>(list: T[], midnight: (d: Date) => number): { day: number; list: T[] }[] {
  const out: { day: number; list: T[] }[] = [];
  for (const e of [...list].sort((a, b) => b.at.getTime() - a.at.getTime())) {
    const day = midnight(e.at);
    const last = out.at(-1);
    if (last?.day === day) last.list.push(e);
    else out.push({ day, list: [e] });
  }
  return out;
}

/** Whether a change says itself that the command line tool or a connected
 *  app made it, as the gateway words that: at its end, before how it ended. */
export const viaOther = (what: string): boolean => / \((from the command line, [^()]*|by the app [^()]*)\)( \([^()]*\))?$/.test(what);

/** One line for each change. */
export const asText = (list: Change[], when: (d: Date) => string): string =>
  list.map((e) => [when(e.at), e.who, (e.what + (e.result ? ` (${e.result})` : '')).replace(/\s+/g, ' ') + (e.undo ? ` (to undo: ${e.undo})` : '')].join('\t')).join('\n') + '\n';
