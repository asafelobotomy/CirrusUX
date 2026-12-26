// Copies to GitHub (docs/GIT.md): the gateway pushes a repository to its
// GitHub address when its way of copying says so, never with force.

export type MirrorMode = 'off' | 'timer' | 'green' | 'always';
export interface MirrorRule { mode: MirrorMode | ''; hours?: number }
export interface MirrorView {
  /** When the GitHub token was set; the token itself never comes back. */
  tokenSet: string | null;
  default: MirrorRule;
  repo?: MirrorRule & { url: string; /** Hours between bring-ins; none is only when asked. */ pull?: number };
  lastCopy?: string;
  error?: string;
  /** When this repository's own token was set, and the name it signs in with. */
  ownSet?: string;
  user?: string;
  /** A token is there to copy with. */
  canCopy?: boolean;
  lastPull?: string;
  pullError?: string;
}

export const MODES: { value: MirrorMode; label: string }[] = [
  { value: 'off', label: 'Never by itself' },
  { value: 'timer', label: 'Every so many hours, what has passed its builds' },
  { value: 'green', label: 'When changes are detected, once all builds pass' },
  { value: 'always', label: 'When changes are detected, whatever the builds say' },
];

/** A rule in words, for the confirmation and Activity. */
export function ruleWords(mode: string, hours: number): string {
  switch (mode) {
    case 'timer': return hours === 1 ? 'every hour, what has passed its builds' : `every ${hours} hours, what has passed its builds`;
    case 'green': return 'when it changes and its builds pass';
    case 'always': return 'whenever it changes, whatever its builds say';
    case '': return "the way the server's own setting says";
  }
  return 'never by itself';
}

export const isGitHub = (u: string): boolean => u.startsWith('https://github.com/');
/** The gateway's rule for where a copy can go (githost.CheckRemoteURL). */
export function validRemoteURL(u: string): boolean {
  if (isGitHub(u)) return /^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9._-]{1,100}$/.test(u);
  if (u.length > 300 || !/^https:\/\/[A-Za-z0-9.-]+(:\d+)?\/[!-~]+$/.test(u) || /[?#@\\'"]/.test(u) || /^https:\/\/github\.com(:|$)/i.test(u)) return false;
  return u.slice(8).split('/').slice(1).every((seg, i, all) => (seg !== '' || i === all.length - 1) && seg !== '.' && seg !== '..' && !seg.startsWith('-')) && !u.endsWith('//');
}
/** GitHub, or the host of an address. */
export function place(u: string): string {
  if (isGitHub(u)) return 'GitHub';
  try { return new URL(u).host || 'the other server'; } catch { return 'the other server'; }
}
export const validHours = (n: number): boolean => Number.isInteger(n) && n >= 1 && n <= 720;

/** The arguments of git_mirror and git_mirror_default for a rule. */
export function ruleArgs(mode: string, hours: number): { mode: string; hours: string } {
  return { mode, hours: mode === 'timer' ? String(hours) : '' };
}

/** How often to bring in, for a confirmation: nothing when only by hand. */
export const pullWords = (pull: string | undefined): string => {
  const n = Number(pull);
  return n > 0 ? ` It also brings in from there every ${n === 1 ? 'hour' : n + ' hours'}, only ever forwards.` : '';
};
