// Git hosting's error codes (docs/GIT-ERRORS.md). The gateway ends a
// message with one, such as "(CG-301)"; the panel finds it there and links
// it to what it means. No imports, so the unit tests run these directly.

export interface CodeInfo { code: string; kind: string; title: string; cause: string; fix: string }

/** A message cut around its first code; code is '' when it has none. */
export function splitCode(text: string): { before: string; code: string; after: string } {
  const m = /\bCG-[1-9]\d\d\b/.exec(text);
  if (!m) return { before: text, code: '', after: '' };
  return { before: text.slice(0, m.index), code: m[0], after: text.slice(m.index + m[0].length) };
}

// "-" can't start a repository's name, so this address is never one's.
export const codeHref = (code = ''): string => '#/git/-/errors' + (code ? '/' + code : '');

/** The code an address after #/git/ asks about: '' for the whole list, null when it isn't one of these pages. */
export function codeRoute(sub: string): string | null {
  const m = /^-\/errors(?:\/([^/]*))?\/?$/.exec(sub);
  return m ? (m[1] ?? '').toUpperCase() : null;
}

const GROUPS: Record<string, string> = {
  1: 'Signing in and tokens', 2: 'Pushes', 3: 'Repositories and what is in them', 4: 'Importing', 5: 'Copies and releases on GitHub', 6: 'Builds', 7: 'Pull requests', 9: 'The server',
};

/** The codes under a heading each, in order. */
export function grouped(list: CodeInfo[]): { title: string; codes: CodeInfo[] }[] {
  const out: { title: string; codes: CodeInfo[] }[] = [];
  for (const c of list) {
    const title = GROUPS[c.code[3]] ?? 'Other';
    if (out.at(-1)?.title !== title) out.push({ title, codes: [] });
    out.at(-1)!.codes.push(c);
  }
  return out;
}

/** What Copy for a report copies: nothing about the person's repositories. */
export const reportText = (c: CodeInfo, version: string): string =>
  `${c.code}: ${c.title}\n${c.cause}\nCirrusUX ${version || '(version not known)'}\n`;
