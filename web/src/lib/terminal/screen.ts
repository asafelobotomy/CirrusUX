// One terminal's screen: xterm.js and its add-ons, loaded only when a
// terminal opens. It lives on while its tab is hidden or another page of
// the panel is open.
import type { Terminal } from '@xterm/xterm';
import type { ISearchOptions, SearchAddon } from '@xterm/addon-search';
import type { TermPrefs } from './prefs';
import type { Scheme } from './schemes';
import { cleanPaste, osc52 } from './paste';

export interface ScreenEvents {
  typed: (data: string | Uint8Array) => void;
  size: (cols: number, rows: number) => void;
  /** True when the page used the key itself. */
  key: (e: KeyboardEvent) => boolean;
  paste: (text: string) => void;
  title: (t: string) => void;
  bell: () => void;
  selected: (text: string) => void;
  /** A program asks to put text on the clipboard. */
  copy: (text: string) => void;
  /** A link whose text isn't its address, or a plain address. */
  link: (url: string, plain: boolean) => void;
  found: (at: number, of: number) => void;
}

export interface Screen {
  term: Terminal;
  show(host: HTMLElement): void;
  hide(): void;
  write(b: Uint8Array | string, old?: boolean): Promise<void>;
  look(p: TermPrefs, s: Scheme): void;
  find(text: string, opts: ISearchOptions, back?: boolean): void;
  endFind(): void;
  /** Everything on the screen and above it, as plain text. */
  text(): string;
  dispose(): void;
}

const isWeb = (u: string) => /^https?:\/\//i.test(u);

function options(p: TermPrefs, s: Scheme) {
  return {
    theme: s.theme, fontSize: p.size, cursorStyle: p.cursor, cursorBlink: p.blink, scrollback: p.scrollback,
    minimumContrastRatio: p.contrast ? 4.5 : 1,
  };
}

export async function makeScreen(prefs: TermPrefs, scheme: Scheme, on: ScreenEvents): Promise<Screen> {
  const [{ Terminal }, { FitAddon }, { SearchAddon }, { WebLinksAddon }, { Unicode11Addon }, { WebglAddon }] = await Promise.all([
    import('@xterm/xterm'), import('@xterm/addon-fit'), import('@xterm/addon-search'), import('@xterm/addon-web-links'),
    import('@xterm/addon-unicode11'), import('@xterm/addon-webgl'), import('@xterm/xterm/css/xterm.css'),
  ]);
  const fontFamily = getComputedStyle(document.documentElement).getPropertyValue('--font-mono').trim() || 'monospace';
  // Measured once, when it opens: the font has to be there by then.
  await Promise.all(['', 'bold '].map((w) => document.fonts.load(`${w}13px ${fontFamily}`))).catch(() => undefined);

  const term = new Terminal({
    ...options(prefs, scheme), fontFamily, allowProposedApi: true, rightClickSelectsWord: false, macOptionIsMeta: true,
    linkHandler: { activate: (_e, url) => { if (isWeb(url)) on.link(url, false); } },
  });
  const fit = new FitAddon();
  const search: SearchAddon = new SearchAddon();
  term.loadAddon(fit);
  term.loadAddon(search);
  term.loadAddon(new WebLinksAddon((_e, url) => { if (isWeb(url)) on.link(url, true); }));
  // Emoji and other wide characters take two cells, as programs expect.
  term.loadAddon(new Unicode11Addon());
  term.unicode.activeVersion = '11';

  const el = document.createElement('div');
  el.style.height = '100%';
  // What was printed before is only shown again: its questions aren't
  // answered twice, and it doesn't ring or copy.
  let old = false;
  term.onData((d) => { if (!old) on.typed(d); });
  term.onBinary((d) => { if (!old) on.typed(Uint8Array.from(d, (c) => c.charCodeAt(0))); });
  term.onResize(({ cols, rows }) => on.size(cols, rows));
  term.onTitleChange(on.title);
  term.onBell(() => { if (!old) on.bell(); });
  term.onSelectionChange(() => { if (term.hasSelection()) on.selected(term.getSelection()); });
  term.attachCustomKeyEventHandler((e) => !(e.type === 'keydown' && on.key(e)));
  term.parser.registerOscHandler(52, (data) => {
    const text = old ? null : osc52(data);
    if (text) on.copy(text);
    return true;
  });
  search.onDidChangeResults((r) => on.found(r.resultIndex + 1, r.resultCount));
  // Before xterm.js, which would send the text as it is.
  el.addEventListener('paste', (e) => {
    e.preventDefault();
    e.stopPropagation();
    on.paste(e.clipboardData?.getData('text/plain') ?? '');
  }, true);
  touchScroll(el, term);

  const refit = () => { if (el.isConnected && el.clientWidth > 0) fit.fit(); };
  const ro = new ResizeObserver(refit);

  return {
    term,
    show(host) {
      host.replaceChildren(el);
      if (!term.element) {
        term.open(el);
        try {
          const gl = new WebglAddon();
          gl.onContextLoss(() => gl.dispose()); // back to drawing with the page
          term.loadAddon(gl);
        } catch {
          /* no WebGL here: xterm.js draws with the page */
        }
      }
      refit();
      ro.observe(el);
    },
    hide() {
      ro.disconnect();
      el.remove();
    },
    async write(b, isOld = false) {
      old = isOld;
      await new Promise<void>((done) => term.write(b, done));
      old = false;
    },
    look(p, s) {
      Object.assign(term.options, options(p, s));
      refit();
    },
    find(text, opts, back = false) {
      const decorations = { matchBackground: '#6b5a1e', matchOverviewRuler: '#d7a94a', activeMatchBackground: '#b8761a', activeMatchColorOverviewRuler: '#ffb84d' };
      try {
        if (back) search.findPrevious(text, { ...opts, decorations });
        else search.findNext(text, { ...opts, decorations });
      } catch {
        on.found(0, 0); // half a regular expression
      }
    },
    endFind() {
      search.clearDecorations();
      term.clearSelection();
    },
    text() {
      const buf = term.buffer.normal;
      let out = '';
      for (let i = 0; i < buf.length; i++) {
        const line = buf.getLine(i);
        const next = buf.getLine(i + 1);
        // A long line that was wrapped is one line again.
        out += line?.translateToString(!next?.isWrapped) + (next?.isWrapped ? '' : '\n');
      }
      return out.trimEnd() + '\n';
    },
    dispose() {
      ro.disconnect();
      term.dispose();
      el.remove();
    },
  };
}

/** Pasting as the shell wants it, without codes hidden in the text. */
export const pasteInto = (s: Screen, text: string): void => s.term.paste(cleanPaste(text));

/** xterm.js 6 doesn't scroll by finger. Full-screen programs get the wheel. */
function touchScroll(el: HTMLElement, term: Terminal): void {
  let y = 0;
  let rest = 0;
  el.addEventListener('touchstart', (e) => { y = e.touches[0].clientY; rest = 0; }, { passive: true });
  el.addEventListener('touchmove', (e) => {
    if (e.touches.length !== 1) return;
    e.preventDefault();
    rest += y - e.touches[0].clientY;
    y = e.touches[0].clientY;
    const row = Math.max(8, el.clientHeight / term.rows);
    const lines = Math.trunc(rest / row);
    if (!lines) return;
    rest -= lines * row;
    if (term.buffer.active.type === 'normal') term.scrollLines(lines);
    else {
      el.querySelector('.xterm-screen')?.dispatchEvent(new WheelEvent('wheel', {
        deltaY: lines * row, clientX: e.touches[0].clientX, clientY: y, bubbles: true, cancelable: true,
      }));
    }
  }, { passive: false });
}
