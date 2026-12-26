// How a person likes their terminal. Saved with the panel's other settings,
// so it is the same on every device.

export interface SavedCommand { name: string; text: string }

export interface TermPrefs {
  /** A scheme's id (schemes.ts); 'panel' follows the panel's theme. */
  scheme: string;
  size: number;
  cursor: 'block' | 'bar' | 'underline';
  blink: boolean;
  scrollback: number;
  /** Lightens or darkens text that is hard to read on the background. */
  contrast: boolean;
  /** Ctrl+C copies a selection and Ctrl+V pastes. */
  easyCopy: boolean;
  copySelect: boolean;
  askPaste: boolean;
  /** Programs may copy to the clipboard (OSC 52), never read it. */
  programCopy: boolean;
  /** Shortcuts changed from their defaults (keys.ts). */
  keys: Record<string, string>;
  saved: SavedCommand[];
}

export const TERM_DEFAULTS: TermPrefs = {
  scheme: 'panel', size: 13, cursor: 'block', blink: true, scrollback: 5000, contrast: true,
  easyCopy: true, copySelect: false, askPaste: true, programCopy: false, keys: {}, saved: [],
};

export const SIZES = { min: 9, max: 28 };
export const clampSize = (n: number): number => Math.max(SIZES.min, Math.min(SIZES.max, Math.round(n)));
