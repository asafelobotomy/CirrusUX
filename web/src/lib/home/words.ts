// Names for the server's own timers, in words.
const NAMES: [RegExp, string][] = [
  [/backup/i, 'system backup'],
  [/clamav|av-scan|freshclam/i, 'virus scan'],
  [/build/i, 'builds'],
];

/** "system-backup.timer" → "system backup"; an unknown unit reads as its name with spaces. */
export function unitName(unit: string): string {
  return NAMES.find(([re]) => re.test(unit))?.[1] ?? unit.replace(/\.(timer|service)$/, '').replace(/^cirrusux-/, '').replace(/-/g, ' ');
}
