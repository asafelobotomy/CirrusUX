// The password manager's copies as the agent reports them.

export interface PasswordRun { end: Date; ok: boolean; items?: number; vaults?: number; bytes?: number; missing?: string; before?: number; /** Vaults with far fewer items than in the copy before. */ shrunk?: number; error?: string }
export interface PasswordCopies { on: boolean; copies: number; running?: boolean; /** The public keys copies are locked to. */ keys?: string[]; last: PasswordRun | null; good: PasswordRun | null }

type WireRun = Omit<PasswordRun, 'end'> & { end: string };
export interface WirePasswords { on: boolean; copies: number; running?: boolean; keys?: string[]; last?: WireRun; good?: WireRun }

const run = (r: WireRun | undefined): PasswordRun | null => (r ? { ...r, end: new Date(r.end) } : null);

export const readPasswords = (w: WirePasswords | undefined): PasswordCopies | null =>
  (w ? { on: w.on, copies: w.copies, running: w.running, keys: w.keys ?? [], last: run(w.last), good: run(w.good) } : null);

/** Where signing in to Proton stands (passwords.Progress). */
export interface Progress { step: '' | 'starting' | 'open' | 'choose' | 'saving' | 'done' | 'failed'; url?: string; vaults?: string[]; /** Places in vaults of those chosen last time. */ copied?: number[]; error?: string; note?: string }

export function readProgress(line: string | undefined): Progress | null {
  try {
    const p = JSON.parse(line ?? '') as Progress;
    // The helper checks the link too; nothing but Proton's own page is shown.
    if (p.url && !/^https:\/\/([a-z0-9-]+\.)*proton\.me\//.test(p.url)) delete p.url;
    return { ...p, step: p.step ?? '' };
  } catch {
    return null;
  }
}

/** What stops a pasted token from being sent; '' when nothing does. */
export function tokenProblem(pasted: string): string {
  const t = pasted.trim().replace(/^export /, '').replace(/^PROTON_PASS_PERSONAL_ACCESS_TOKEN=/, '').replace(/^["']+|["']+$/g, '');
  return /^[\x21-\x7e]{20,4000}$/.test(t) ? '' : 'Paste the whole access token: one line, without spaces';
}

/** The last run in a sentence. */
export function countLine(r: PasswordRun): string {
  const n = (x: number, one: string) => `${x} ${one}${x === 1 ? '' : 's'}`;
  return `${n(r.items ?? 0, 'item')} in ${n(r.vaults ?? 0, 'vault')}`;
}
