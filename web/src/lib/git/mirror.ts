// Copies to GitHub (docs/GIT.md): the gateway pushes a repository to its
// GitHub address when its way of copying says so, never with force.

export type MirrorMode = 'off' | 'timer' | 'green' | 'always';
export interface MirrorRule { mode: MirrorMode | ''; hours?: number }
export interface MirrorView {
  /** When the GitHub token was set; the token itself never comes back. */
  tokenSet: string | null;
  default: MirrorRule;
  repo?: MirrorRule & { url: string };
  lastCopy?: string;
  error?: string;
}

export const MODES: { value: MirrorMode; label: string }[] = [
  { value: 'off', label: 'Never by itself' },
  { value: 'timer', label: 'Every so many hours, what has passed its builds' },
  { value: 'green', label: 'When changes are detected, once all builds pass' },
  { value: 'always', label: 'When changes are detected, whatever the builds say' },
];

/** A rule in words, for the confirmation and the Changelog. */
export function ruleWords(mode: string, hours: number): string {
  switch (mode) {
    case 'timer': return hours === 1 ? 'every hour, what has passed its builds' : `every ${hours} hours, what has passed its builds`;
    case 'green': return 'when it changes and its builds pass';
    case 'always': return 'whenever it changes, whatever its builds say';
    case '': return "the way the server's own setting says";
  }
  return 'never by itself';
}

export const validGitHubURL = (u: string): boolean => /^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9._-]{1,100}$/.test(u);
export const validHours = (n: number): boolean => Number.isInteger(n) && n >= 1 && n <= 720;

/** The arguments of git_mirror and git_mirror_default for a rule. */
export function ruleArgs(mode: string, hours: number): { mode: string; hours: string } {
  return { mode, hours: mode === 'timer' ? String(hours) : '' };
}
