// The second place backups are copied to: its settings, and what the server
// says about it. The rules are internal/offsite's.

export interface CopySettings {
  kind: 'sftp' | 's3';
  host?: string; port?: number; user?: string;
  endpoint?: string; region?: string; bucket?: string; accessKey?: string;
  folder?: string;
  keep: number;
}
export interface CopyLast { end: Date; ok: boolean; copied: number; bytes: number; kept: number; error?: string }
export interface BackupCopy { settings: CopySettings; where: string; publicKey?: string; hostKey?: string; running?: boolean; last: CopyLast | null }

/** As the agent reports it. */
export interface WireCopy extends Omit<BackupCopy, 'last'> { last?: Omit<CopyLast, 'end'> & { end: string } }

export const readCopy = (w: WireCopy | undefined): BackupCopy | null => (w?.settings ? { ...w, last: w.last ? { ...w.last, end: new Date(w.last.end) } : null } : null);

const host = /^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$/;
const folder = /^\/?[A-Za-z0-9._-]+(\/[A-Za-z0-9._-]+)*$/;

/** What stops these from being saved, in words; '' when nothing does. */
export function copyProblem(s: CopySettings, secret: string, hasSecret: boolean): string {
  const badFolder = !!s.folder && (!folder.test(s.folder) || s.folder.split('/').includes('..'));
  if (s.kind === 'sftp') {
    if (!s.host || !(host.test(s.host) || /^[0-9a-f:]+$/i.test(s.host))) return 'Fill in the address, such as nas.example.net';
    if (!s.port || s.port < 1 || s.port > 65535) return 'The port must be 1 to 65535';
    if (!/^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$/.test(s.user ?? '')) return 'Fill in the account to log in as';
    if (!s.folder) return 'Name a folder for the copies';
  } else {
    if (!/^https?:\/\/[A-Za-z0-9.:[\]-]+\/?$/.test(s.endpoint ?? '')) return 'Fill in the endpoint, such as https://s3.example.com';
    if (!/^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/.test(s.bucket ?? '')) return 'Fill in the bucket';
    if (!s.accessKey) return 'Fill in the access key ID';
    if (!secret && !hasSecret) return 'Fill in the secret access key';
    if (s.folder?.startsWith('/')) return "A folder in a bucket doesn't start with /";
  }
  if (badFolder) return 'Use letters, digits, dots, dashes and underscores in the folder';
  if (!Number.isInteger(s.keep) || s.keep < 0 || s.keep > 1000) return 'Keep 1 to 1000 copies, or 0 for all';
  return '';
}

export function whereOf(s: CopySettings): string {
  if (s.kind === 'sftp') return `${s.folder} on ${s.host}`;
  let at = s.endpoint ?? '';
  try { at = new URL(at).host; } catch { /* shown as typed */ }
  return `${s.bucket}${s.folder ? `/${s.folder}` : ''} on ${at}`;
}

/** The action's arguments. Empty ones are left out. */
export function copyArgs(s: CopySettings): Record<string, string> {
  const all = s.kind === 'sftp'
    ? { mode: 'sftp', name: s.host, port: String(s.port ?? ''), user: s.user, file: s.folder, keep: String(s.keep) }
    : { mode: 's3', url: s.endpoint, region: s.region, bucket: s.bucket, key: s.accessKey, file: s.folder, keep: String(s.keep) };
  return Object.fromEntries(Object.entries(all).filter(([, v]) => v)) as Record<string, string>;
}

/** Whether a paste holds one secret age key: the key itself or its whole file. */
export const hasAgeKey = (pasted: string) => (pasted.match(/(^|\s)AGE-SECRET-KEY-[A-Z0-9-]{40,}(?=\s|$)/g) ?? []).length === 1;
