// Words in a commit message or a to-do that become links: #12 is the
// repository's own pull request 12, and each rule of the repository
// turns PREFIX12 into its address with the number put in.

export interface LinkRule { prefix: string; url: string }
export interface Piece { text: string; href?: string; outside?: boolean }

const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

export function linkify(text: string, repo: string, rules: LinkRule[] = []): Piece[] {
  const good = rules.filter((r) => /^https?:\/\//.test(r.url) && r.url.includes('<num>') && r.prefix);
  // Longest prefix first, so TICKET- wins over T.
  const alts = [...good].sort((a, b) => b.prefix.length - a.prefix.length).map((r) => esc(r.prefix));
  const re = new RegExp(`(?<![A-Za-z0-9_/])(${['#', ...alts].join('|')})(\\d{1,9})(?![A-Za-z0-9_])`, 'g');
  const out: Piece[] = [];
  let at = 0;
  for (const m of text.matchAll(re)) {
    const rule = good.find((r) => r.prefix === m[1]);
    // A rule for # itself takes the place of the pull request link.
    const href = rule ? rule.url.replace('<num>', m[2]) : `#/git/${encodeURIComponent(repo)}/pull/${Number(m[2])}`;
    if (m.index > at) out.push({ text: text.slice(at, m.index) });
    out.push({ text: m[0], href, outside: !!rule });
    at = m.index + m[0].length;
  }
  if (at < text.length) out.push({ text: text.slice(at) });
  return out;
}

/** Reads rules typed one a line, as "PREFIX address". */
export function parseRules(typed: string): LinkRule[] {
  return typed.split('\n').map((l) => l.trim().split(/\s+/)).filter((f) => f[0]).map((f) => ({ prefix: f[0], url: f.slice(1).join('') }));
}
export const ruleOK = (r: LinkRule) =>
  /^[A-Za-z][A-Za-z0-9_]{0,19}[-#]?$/.test(r.prefix) && /^https?:\/\/[^\s/@"']+\/[!-~]*$/.test(r.url) && !/["']/.test(r.url) && r.url.split('<num>').length === 2 && r.url.length <= 300;
export const formatRules = (rules: LinkRule[]) => rules.map((r) => `${r.prefix}=${r.url}`).join(' ');
