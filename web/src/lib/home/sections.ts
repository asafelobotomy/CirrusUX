// Home's sections, in the order they start in. The owner can switch them
// off and move them (Edit this page); a new section shows by itself.
import { settings } from '../state/settings.svelte';

export interface Section { id: string; label: string; hint: string; half?: boolean }

export const SECTIONS: Section[] = [
  { id: 'power', label: 'Power', hint: 'Awake or asleep, and what comes next' },
  { id: 'needs', label: 'Needs you', hint: 'What is waiting for a decision' },
  { id: 'apps', label: 'Your apps', hint: 'Open each one in a new tab' },
  { id: 'stats', label: 'At a glance', hint: 'Backups, security, storage and temperature' },
  { id: 'changes', label: 'Latest changes', hint: 'The last three, with Undo', half: true },
  { id: 'ask', label: 'Ask in plain words', hint: 'Questions for the assistant', half: true },
];

/** Every section in the owner's order, ones they haven't placed last. */
export function ordered(order: string[]): Section[] {
  const at = (id: string) => (order.includes(id) ? order.indexOf(id) : order.length + SECTIONS.findIndex((s) => s.id === id));
  return [...SECTIONS].sort((a, b) => at(a.id) - at(b.id));
}

export const sections = (): Section[] => ordered(settings.home.order);
export const isOn = (id: string): boolean => !settings.home.hidden.includes(id);

export function setOn(id: string, on: boolean): void {
  settings.home.hidden = on ? settings.home.hidden.filter((x) => x !== id) : [...settings.home.hidden, id];
}

export function moveSection(id: string, by: -1 | 1): void {
  const ids = sections().map((s) => s.id);
  const i = ids.indexOf(id);
  if (i + by < 0 || i + by >= ids.length) return;
  [ids[i], ids[i + by]] = [ids[i + by], ids[i]];
  settings.home.order = ids;
}
