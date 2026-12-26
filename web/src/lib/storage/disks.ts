// What each disk says about its own health (internal/disks).
export interface Disk {
  device: string; model?: string; serial?: string; kind: 'hdd' | 'ssd' | 'nvme'; bytes: number;
  health: 'ok' | 'warn' | 'failing' | 'unknown';
  problems?: { kind: string; text: string }[];
  tempC?: number; hours?: number; worn?: number; note?: string; readAt?: string; asleep?: boolean;
}

export const KIND = { hdd: 'Hard disk', ssd: 'SSD', nvme: 'NVMe SSD' };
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
