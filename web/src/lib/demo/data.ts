// Sample data for demo mode (no gateway): a home media server on 1 Nov 2026.
import { at } from '../time.svelte';

import type { Disk } from '../storage/disks';
import type { Health } from '../state/live.svelte';

export interface Container {
  id: string;
  name: string;
  app: string;
  image: string;
  tag: string;
  port: number | null;
  health: Health;
  upSince: Date | null;
  restart: string;
  memMb: number;
  /** Percent of the machine, and bytes a second; null when not known. */
  cpu: number | null;
  netIn: number | null;
  netOut: number | null;
  leftover?: boolean;
}

export const containers: Container[] = [
  { id: 'jf', name: 'jellyfin', app: 'Jellyfin', image: 'jellyfin/jellyfin', tag: '10.11.11', port: 8096, health: 'healthy', upSince: at('20:20'), restart: 'always', memMb: 412, cpu: 14.2, netIn: 42000, netOut: 2100000 },
  { id: 'nd', name: 'navidrome', app: 'Navidrome', image: 'deluan/navidrome', tag: '0.64.2', port: 40108, health: 'running', upSince: at('20:20'), restart: 'always', memMb: 58, cpu: 0.4, netIn: 3000, netOut: 21000 },
  { id: 'abs', name: 'audiobookshelf', app: 'Audiobookshelf', image: 'advplyr/audiobookshelf', tag: '2.37.2', port: 40096, health: 'running', upSince: at('20:20'), restart: 'always', memMb: 96, cpu: 0.3, netIn: 2000, netOut: 5000 },
  { id: 'kv', name: 'kavita', app: 'Kavita', image: 'lscr.io/linuxserver/kavita', tag: 'v0.9.1.4-ls130', port: 5000, health: 'running', upSince: at('20:20'), restart: 'unless-stopped', memMb: 131, cpu: 0.2, netIn: 1000, netOut: 2000 },
  { id: 'tmm', name: 'tinymediamanager', app: 'tinyMediaManager', image: 'tinymediamanager/tinymediamanager', tag: '5.3.5', port: 4000, health: 'running', upSince: at('20:20'), restart: 'unless-stopped', memMb: 388, cpu: 1.1, netIn: 9000, netOut: 4000 },
  { id: 'pic', name: 'musicbrainz-picard-1', app: 'Picard', image: 'mikenye/picard', tag: '2.13.3', port: 5800, health: 'running', upSince: at('20:20'), restart: 'unless-stopped', memMb: 174, cpu: 0.1, netIn: 200, netOut: 300 },
  { id: 'ng', name: 'nginx_server', app: 'nginx (leftover)', image: 'nginx', tag: 'latest', port: null, health: 'exited', upSince: null, restart: 'no', memMb: 0, cpu: null, netIn: null, netOut: null, leftover: true },
];

export interface Backup {
  file: string;
  at: Date;
  sizeGb: number;
  encrypted: boolean;
}

export const backups: Backup[] = [
  { file: 'homeserver-system-2026-11-01_0330.tar.zst.age', at: at('03:30'), sizeGb: 2.1, encrypted: true },
  { file: 'homeserver-system-2026-10-31_0331.tar.zst.age', at: at('03:31', '2026-10-31'), sizeGb: 2.1, encrypted: true },
  { file: 'homeserver-system-2026-10-30_0935.tar.zst', at: at('09:35', '2026-10-30'), sizeGb: 2.3, encrypted: false },
];

export const lastBackupRun = { start: at('03:30'), end: at('03:31'), ok: true, sizeGb: 2.0 };
export const nextBackup = at('03:30', '2026-11-02');
export const nextAvScan = at('04:30', '2026-11-08');

export interface Folder { name: string; path: string; gb: number; note?: string }

export const disk = { totalGb: 1900, usedGb: 1346, linkMbps: 480, expectedMbps: 5000 };
export const folders: Folder[] = [
  { name: 'TV Shows', path: 'Video/TV Shows', gb: 857, note: '38 series' },
  { name: 'Movies', path: 'Video/Movies', gb: 371, note: '178 titles' },
  { name: 'Music', path: 'Audio/Music', gb: 36, note: '≈1,393 tracks' },
  { name: 'Audiobooks', path: 'Audio/Audiobooks', gb: 24, note: '≈34 items' },
  { name: 'Other video', path: 'Video/…', gb: 9.5, note: 'not in a library' },
  { name: 'System backups', path: 'BackUp', gb: 6.1 },
  { name: 'Archive', path: '_Archive-pending-deletion', gb: 1.6, note: 'awaiting review' },
  { name: 'Books', path: 'Books', gb: 0.27 },
];

/** CPU temperature samples (°C), one per 5 min over the last 2 hours. */
export const temps = [36, 35, 35, 34, 34, 35, 38, 41, 44, 43, 40, 39, 38, 39, 41, 46, 52, 49, 44, 42, 41, 41, 40, 41];

export const usage = { cpu: 17.4, cpus: 4, memTotal: 16.6e9, memUsed: 6.1e9, netIn: 58e3, netOut: 2.2e6 };

export const smart: Disk[] = [
  { device: 'nvme0n1', model: 'Example NVMe 500', serial: '3F2A', kind: 'nvme', bytes: 500e9, health: 'ok', tempC: 41, hours: 14200, worn: 6, readAt: at('18:20').toISOString() },
  { device: 'sda', model: 'Example Drive 2TB', serial: '7K1C', kind: 'hdd', bytes: 2000e9, health: 'warn', problems: [{ kind: 'reallocated', text: '8 damaged sectors replaced with spares' }], tempC: 36, hours: 41200, readAt: at('14:20').toISOString(), asleep: true },
];

export type Segment = { from: Date; to: Date | null; state: 'awake' | 'asleep'; reason?: string };

export const timeline: Segment[] = [
  { from: at('00:00'), to: at('03:27'), state: 'asleep' },
  { from: at('03:27'), to: at('04:02'), state: 'awake', reason: 'RTC: nightly backup' },
  { from: at('04:02'), to: at('04:35'), state: 'asleep' },
  { from: at('04:35'), to: at('05:41'), state: 'awake', reason: 'RTC: weekly ClamAV scan' },
  { from: at('05:41'), to: at('09:12'), state: 'asleep' },
  { from: at('09:12'), to: at('12:40'), state: 'awake', reason: 'Woken from the panel' },
  { from: at('12:40'), to: at('17:24'), state: 'asleep' },
  { from: at('17:24'), to: at('18:08'), state: 'awake', reason: 'Woken by admin box' },
  { from: at('18:08'), to: at('18:16'), state: 'asleep' },
  { from: at('18:16'), to: at('18:33'), state: 'awake', reason: 'TV streamer (ignored, 2-min blip)' },
  { from: at('18:33'), to: at('19:24'), state: 'asleep' },
  { from: at('19:24'), to: at('19:56'), state: 'awake', reason: 'Woken by admin box' },
  { from: at('19:56'), to: at('20:20'), state: 'asleep' },
  { from: at('20:20'), to: null, state: 'awake', reason: 'Woken by admin box' },
];

export const security = {
  fail2ban: { jail: 'sshd', banned: 0, totalBans: 3 },
  clamav: { at: at('04:38'), files: 24098, infected: 0 },
  firewall: [
    { chain: 'DOCKER-USER', ok: true },
    { chain: 'INPUT-LAN-ONLY', ok: true },
  ],
  egressTop: [
    { dest: 'Tailscale DERP / peers', share: 0.71 },
    { dest: 'DNS-over-HTTPS (tailnet resolver)', share: 0.22 },
    { dest: 'repo.jellyfin.org', share: 0.04 },
    { dest: 'Other', share: 0.03 },
  ],
};

export const updates = [
  { name: 'tailscale', from: '1.104.2', to: '1.104.4', kind: 'apt' },
  { name: 'tzdata', from: '2026e', to: '2026f', kind: 'apt' },
];

export interface ChangeEntry {
  at: Date;
  who: string;
  what: string;
  /** How it ended, or why it failed. */
  result?: string;
  /** Live mode: all of it can be fetched under this id. */
  id?: string;
  full?: boolean;
  /** It only started something, whose end is added later. */
  job?: string;
  undo?: string;
  /** Live mode: the action that reverses this one. */
  undoAction?: { action: string; args?: Record<string, string> };
}

export const changelog: ChangeEntry[] = [
  { at: at('20:20'), who: 'gateway', what: 'Woke homeserver' },
  { at: at('16:05'), who: 'gateway', what: 'Switched Wake-on-LAN to magic packet only (g)', undo: 'ethtool -s enp1s0 wol ug' },
  { at: at('03:31'), who: 'system-backup', what: 'Nightly backup finished, 2.0 GB, encrypted' },
  { at: at('11:12', '2026-10-31'), who: 'gateway', what: 'Encrypted backups with age (recipients file)', undo: 'restore age-recipients.txt.bak-20261031-1110' },
  { at: at('15:40', '2026-10-30'), who: 'gateway', what: 'Removed the x-bit from 7,015 media files' },
];

/** Idle-check config (IDLE_MIN, GRACE_MIN). */
export const idleConf = { idleMin: 30, graceMin: 15 };
