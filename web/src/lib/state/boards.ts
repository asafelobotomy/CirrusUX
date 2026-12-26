// Saved boards brought up to date with renamed widgets.
import type { Board } from './layout.svelte';

/** Widget types renamed between versions: old → new. */
const RENAMED: Record<string, string> = { grok: 'assistant' };

/** The Home board as every panel had it before Home became its own page:
 *  each device's widgets as type, width and height. */
const OLD_HOME: Record<string, string> = {
  desktop: 'power 5x4, apps 7x2, timeline 7x2, backups 4x2, security 3x2, containers 5x4, storage 4x2, temps 3x2, assistant 5x2, changelog 7x2',
  tablet: 'power 4x4, apps 4x4, timeline 8x2, backups 4x2, security 4x2, containers 8x4, storage 4x3, temps 4x3, assistant 4x2, changelog 8x3',
  phone: 'power 4x4, apps 4x3, timeline 4x2, backups 4x2, security 4x2, containers 4x5, storage 4x3, temps 4x2, assistant 4x2, changelog 4x3',
};

const untouchedHome = (b: Board) =>
  b.id === 'home' && Object.entries(b.layouts).every(([device, items]) => items.map((i) => `${i.type} ${i.w}x${i.h}`).join(', ') === OLD_HOME[device]);

/** Brings saved boards up to date with renamed widgets, in place. The old
 *  Home board goes if nobody changed it: Home shows the same by itself. */
export function migrateBoards(list: Board[]): Board[] {
  for (const b of list) {
    for (const items of Object.values(b.layouts)) {
      for (const it of items) it.type = RENAMED[it.type] ?? it.type;
    }
  }
  return list.filter((b) => !untouchedHome(b));
}
