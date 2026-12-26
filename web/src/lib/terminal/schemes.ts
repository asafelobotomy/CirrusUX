// The terminal's color schemes: the 16 colors programs name by number, and
// what is around them. "Panel" is made from the panel's own theme.
import type { ITheme } from '@xterm/xterm';
import type { Theme } from '../theme/themes';

export interface Scheme { id: string; name: string; theme: ITheme }

const NAMES = ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'] as const;

/** background, foreground, cursor, selection, then the 8 colors and the 8 bright ones. */
function scheme(id: string, name: string, base: string, normal: string, bright: string): Scheme {
  const hex = (s: string) => s.split(' ').map((c) => '#' + c);
  const [background, foreground, cursor, selectionBackground] = hex(base);
  const theme: ITheme = { background, foreground, cursor, cursorAccent: background, selectionBackground };
  hex(normal).forEach((c, i) => (theme[NAMES[i]] = c));
  hex(bright).forEach((c, i) => (theme[`bright${NAMES[i][0].toUpperCase()}${NAMES[i].slice(1)}` as 'brightRed'] = c));
  return { id, name, theme };
}

export const PANEL = 'panel';

export const SCHEMES: Scheme[] = [
  scheme('tokyo-night', 'Tokyo Night', '1a1b26 c0caf5 c0caf5 33467c',
    '15161e f7768e 9ece6a e0af68 7aa2f7 bb9af7 7dcfff a9b1d6', '414868 f7768e 9ece6a e0af68 7aa2f7 bb9af7 7dcfff c0caf5'),
  scheme('catppuccin-mocha', 'Catppuccin Mocha', '1e1e2e cdd6f4 f5e0dc 585b70',
    '45475a f38ba8 a6e3a1 f9e2af 89b4fa f5c2e7 94e2d5 bac2de', '585b70 f38ba8 a6e3a1 f9e2af 89b4fa f5c2e7 94e2d5 a6adc8'),
  scheme('dracula', 'Dracula', '282a36 f8f8f2 f8f8f2 44475a',
    '21222c ff5555 50fa7b f1fa8c bd93f9 ff79c6 8be9fd f8f8f2', '6272a4 ff6e6e 69ff94 ffffa5 d6acff ff92df a4ffff ffffff'),
  scheme('nord', 'Nord', '2e3440 d8dee9 d8dee9 434c5e',
    '3b4252 bf616a a3be8c ebcb8b 81a1c1 b48ead 88c0d0 e5e9f0', '4c566a bf616a a3be8c ebcb8b 81a1c1 b48ead 8fbcbb eceff4'),
  scheme('gruvbox-dark', 'Gruvbox Dark', '282828 ebdbb2 ebdbb2 504945',
    '282828 cc241d 98971a d79921 458588 b16286 689d6a a89984', '928374 fb4934 b8bb26 fabd2f 83a598 d3869b 8ec07c ebdbb2'),
  scheme('solarized-dark', 'Solarized Dark', '002b36 839496 93a1a1 073642',
    '073642 dc322f 859900 b58900 268bd2 d33682 2aa198 eee8d5', '586e75 cb4b16 859900 b58900 268bd2 6c71c4 2aa198 fdf6e3'),
  scheme('solarized-light', 'Solarized Light', 'fdf6e3 657b83 586e75 eee8d5',
    '073642 dc322f 859900 b58900 268bd2 d33682 2aa198 eee8d5', '586e75 cb4b16 859900 b58900 268bd2 6c71c4 2aa198 93a1a1'),
  scheme('catppuccin-latte', 'Catppuccin Latte', 'eff1f5 4c4f69 dc8a78 acb0be',
    '5c5f77 d20f39 40a02b df8e1d 1e66f5 ea76cb 179299 acb0be', '6c6f85 d20f39 40a02b df8e1d 1e66f5 ea76cb 179299 bcc0cc'),
];

/** The panel's theme as a terminal's: its background, text and state colors. */
export function panelScheme(t: Theme, accent = t.tokens.accent): Scheme {
  const c = t.tokens;
  const dark = t.scheme === 'dark';
  const cyan = dark ? '#5fd4d6' : '#0f7f86';
  const normal = { red: c.bad, green: c.ok, yellow: c.warn, blue: c.info, magenta: c.sleep, cyan };
  return {
    id: PANEL, name: 'Same as the panel',
    theme: {
      background: c.bg, foreground: c.text, cursor: accent, cursorAccent: c.bg, selectionBackground: `${accent}55`,
      black: dark ? c['surface-3'] : c.text, white: dark ? c['text-muted'] : c['surface-3'],
      brightBlack: c['text-faint'], brightWhite: dark ? c.text : c.surface,
      ...normal,
      brightRed: c.bad, brightGreen: c.ok, brightYellow: c.warn, brightBlue: c.info, brightMagenta: c.sleep, brightCyan: cyan,
    },
  };
}

export function schemeById(id: string, panel: Theme, accent?: string): Scheme {
  return SCHEMES.find((s) => s.id === id) ?? panelScheme(panel, accent);
}
