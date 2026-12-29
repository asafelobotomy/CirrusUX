// What each disk says about its own health (internal/disks).
export interface Disk {
  device: string; model?: string; serial?: string; kind: 'hdd' | 'ssd' | 'nvme' | 'virtual' | 'card'; bytes: number;
  health: 'ok' | 'warn' | 'failing' | 'unknown';
  problems?: { kind: string; text: string }[];
  tempC?: number; hours?: number; worn?: number; note?: string; readAt?: string; asleep?: boolean;
  /** Nothing on it is mounted or part of another disk. */
  unused?: boolean;
}

export const KIND = { hdd: 'Hard disk', ssd: 'SSD', nvme: 'NVMe SSD', virtual: 'Virtual disk', card: 'Memory card' };
export const HEALTH = {
  ok: { word: 'Healthy', tone: 'ok' }, warn: { word: 'Watch it', tone: 'warn' },
  failing: { word: 'Failing', tone: 'bad' }, unknown: { word: 'Not known', tone: 'neutral' },
} as const;

export const diskName = (d: Disk): string => d.model || d.device;

/** How long it has been running: "2.3 years", "40 days". */
export function age(hours: number): string {
  const days = hours / 24;
  if (days >= 365) return `${(days / 365).toFixed(1)} years`;
  return days >= 2 ? `${Math.round(days)} days` : `${hours} hours`;
}

/** The disks nothing uses, as "vdb, 4 GB": new, or never set up. */
export const unusedDisks = (disks: Disk[]): Disk[] => disks.filter((d) => d.unused);

/** "1 disk is not in use: vdb, 4 GB." size says how big, as the page writes sizes. */
export const unusedLine = (unused: Disk[], size: (bytes: number) => string): string =>
  `${unused.length === 1 ? '1 disk is' : `${unused.length} disks are`} not in use: ${unused.map((d) => `${d.device}, ${size(d.bytes)}`).join('; ')}.`;

/** Why the card has no word on health, when no disk here gives one. */
export function silentWhy(disks: Disk[]): string | undefined {
  if (!disks.length) return 'No disks found. This server may be a container.';
  if (disks.every((d) => d.kind === 'virtual')) return "This server's disks are virtual, and don't report their health.";
  if (disks.every((d) => d.kind === 'virtual' || d.kind === 'card')) return "This server's disks don't report their health.";
  return undefined;
}
