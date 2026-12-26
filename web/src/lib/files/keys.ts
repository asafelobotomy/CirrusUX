// Keys for the whole page.

/** Whether a key is meant for the page, not for a dialog, a menu or a field. */
export function forPage(e: KeyboardEvent): boolean {
  const on = e.target instanceof Element ? e.target : null;
  return !e.defaultPrevented && !on?.closest('textarea, select, [contenteditable], [role=tablist], [role=radiogroup], input:not([type=checkbox])')
    && !document.querySelector('dialog[open], [popover]:popover-open:not([popover=manual])');
}

const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
/** How a menu shows a key: Ctrl+C, or ⌘C on a Mac. */
export const withCtrl = (key: string): string => (mac ? '⌘' : 'Ctrl+') + key;
