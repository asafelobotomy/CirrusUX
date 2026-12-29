// Server data the widgets show. Starts as the sample data (demo mode) and
// is replaced from the gateway's snapshot in live mode (lib/sync.svelte.ts).
import * as data from '../demo/data';
import { mode } from '../api.svelte';
import { agentRuns } from './agentActions';
import type { BuildLimits } from '../git/builds';
import type { BackupCopy } from '../backups/copy';
import type { PasswordCopies } from '../backups/passwordsWire';
import type { Disk } from '../storage/disks';
import type { Install } from '../release';
import type { AccessInfo, NetEdit, NetworkInfo } from '../access';
import { access as sampleAccess, netEdit as sampleNetEdit, network as sampleNetwork } from '../demo/access';

export type Health = 'healthy' | 'running' | 'starting' | 'paused' | 'unhealthy' | 'exited';

export interface BackupRun { start: Date; end: Date; ok: boolean; sizeGb: number; running: boolean; summary?: string }
export interface DiskInfo { totalGb: number; usedGb: number; linkMbps: number }
export interface SecurityInfo {
  /** Addresses banned by fail2ban; null when no jail is set up. */
  banned: number | null;
  /** Configured firewall rule checks. */
  firewall: { chain: string; ok: boolean }[];
  /** found: the infected files' paths, the first 20. running: the next scan runs now. */
  clamav: { at: Date; files: number; infected: number; found?: string[]; running?: boolean } | null;
}

/** What the whole machine uses; the rates are averages since the report before. */
export interface Usage { cpu?: number; cpus: number; memTotal: number; memUsed: number; swapTotal?: number; swapUsed?: number; netIn?: number; netOut?: number }

export const live = $state({
  containers: data.containers.map((c) => ({ ...c })),
  changelog: data.changelog.map((c) => ({ ...c })),
  lastBackupRun: { ...data.lastBackupRun, running: false } as BackupRun | null,
  backups: data.backups.map((b) => ({ ...b })),
  /** When the backup timer fires next; null when unknown. */
  nextBackup: data.nextBackup as Date | null,
  /** The second place backups are copied to; null when that is off. */
  backupCopy: null as BackupCopy | null,
  passwords: null as PasswordCopies | null,
  nextWakes: [
    { at: data.nextBackup, unit: 'system-backup.timer' },
    { at: data.nextAvScan, unit: 'clamav-weekly-scan.timer' },
  ],
  disk: { ...data.disk } as DiskInfo | null,
  folders: data.folders.map((f) => ({ ...f })),
  temps: [...data.temps],
  /** Null from an older agent. */
  usage: { ...data.usage } as Usage | null,
  /** Each disk's own health reading. */
  disks: structuredClone(data.smart) as Disk[],
  timeline: data.timeline.map((s) => ({ ...s })),
  security: {
    banned: data.security.fail2ban.banned,
    firewall: data.security.firewall.map((f) => ({ ...f })),
    clamav: { ...data.security.clamav },
  } as SecurityInfo | null,
  updates: data.updates.map((u) => ({ ...u })),
  idle: { ...data.idleConf },
  /** Notices not read yet (pages/Notices). */
  unread: 1,
  /** Sections the agent could not collect. */
  problems: [] as string[],
  /** Version of the agent that sent the last snapshot. */
  agentVersion: '',
  /** The server's own CirrusUX install; null when the agent didn't say (an older agent). */
  install: { managed: true, current: 'v0.8.1', previous: 'v0.8.0' } as Install | null,
  /** Actions the agent runs; empty when it didn't say (an older agent), which allows all. */
  actions: [] as string[],
  /** Accounts, SSH keys, SFTP and FTPS (the access module); null when not reported. */
  access: structuredClone(sampleAccess) as AccessInfo | null,
  /** DNS and Tailscale settings the panel can change (the network-edit module); null when not reported. */
  netEdit: structuredClone(sampleNetEdit) as NetEdit | null,
  /** The server's interfaces, gateway and DNS; null from an older agent. */
  network: structuredClone(sampleNetwork) as NetworkInfo | null,
  /** What a build may use there; null when it can't build. */
  buildLimits: { memoryMB: 2048, cpus: 2, minutes: 60, parallel: 2, cacheMB: 5120, artifactsMB: 256, root: false } as BuildLimits | null,
  /** The agent speaks an older protocol than the gateway, or a newer one. */
  agentTooOld: false,
  gatewayTooOld: false,
});

/** Why a button is disabled when the agent can't run an action. */
export const UPDATE_HINT = 'Update CirrusUX on the server to use this';

const NOT_ALLOWED = "Your account can't do this";
/** Why the gateway won't have an action. It refuses the owner only what would bring in someone else. */
export const notAllowed = (): string => (mode.onePerson ? 'CirrusUX is for one person, so accounts can\'t be added' : NOT_ALLOWED);

/** Whether this action can be asked for: the server's agent knows it, and
 *  the signed-in person may. Always true for sample data. */
export function agentCan(action: string): boolean {
  return !mode.cannot.includes(action) && agentRuns(live.actions, live.agentTooOld || live.gatewayTooOld, action);
}

/** A tooltip for a control that needs the action: why it can't be used, else nothing. */
export const needsAgent = (action: string): string | undefined =>
  mode.cannot.includes(action) ? notAllowed() : agentCan(action) ? undefined : UPDATE_HINT;
