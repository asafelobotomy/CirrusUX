// Where a tip goes, and when it opens. Shared by Info (the ⓘ after a title)
// and Button (what its icon means, why it can't be pressed). It opens on hover,
// focus and tap, so a phone and a keyboard get it too, and can be pointed at
// without closing. Where a tap does something (`acts`), holding opens it.

export interface Box { left: number; top: number; width: number; height: number }

/** Under the thing it explains, or above when there's no room, always on screen. */
export function placeTip(a: Box, tip: { width: number; height: number }, view: { width: number; height: number }): { left: number; top: number } {
  const edge = 8, gap = 6;
  const left = Math.max(edge, Math.min(a.left + a.width / 2 - tip.width / 2, view.width - tip.width - edge));
  const below = a.top + a.height + gap;
  const top = below + tip.height + edge <= view.height ? below : Math.max(edge, a.top - tip.height - gap);
  return { left, top };
}

/** Opens `tip` (a manual popover) for `anchor`. Returns what takes it all off again. */
export function attachTip(anchor: HTMLElement, tip: HTMLElement, acts = false): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const isOpen = (): boolean => tip.matches(':popover-open');
  const show = (): void => {
    clearTimeout(timer);
    if (isOpen()) return;
    tip.showPopover();
    const at = placeTip(anchor.getBoundingClientRect(), { width: tip.offsetWidth, height: tip.offsetHeight }, { width: document.documentElement.clientWidth, height: innerHeight });
    tip.style.left = `${at.left}px`;
    tip.style.top = `${at.top}px`;
  };
  const hide = (): void => {
    clearTimeout(timer);
    if (isOpen()) tip.hidePopover();
  };
  const later = (fn: () => void, ms: number): void => {
    clearTimeout(timer);
    timer = setTimeout(fn, ms);
  };

  const off = new AbortController();
  const on = <K extends keyof HTMLElementEventMap>(el: HTMLElement, type: K, fn: (e: HTMLElementEventMap[K]) => void): void =>
    el.addEventListener(type, fn, { signal: off.signal });
  // A finger has no hover: its tap arrives as a click.
  on(anchor, 'pointerenter', (e) => e.pointerType === 'mouse' && later(show, 150));
  on(anchor, 'pointerleave', (e) => e.pointerType === 'mouse' && later(hide, 200));
  on(tip, 'pointerenter', () => clearTimeout(timer));
  on(tip, 'pointerleave', (e) => e.pointerType === 'mouse' && later(hide, 200));
  on(anchor, 'focus', () => anchor.matches(':focus-visible') && show());
  on(anchor, 'blur', hide);
  if (acts) {
    let held = false;
    on(anchor, 'pointerdown', (e) => {
      held = false;
      if (e.pointerType !== 'mouse') later(() => { held = true; show(); }, 450);
    });
    for (const end of ['pointerup', 'pointercancel', 'pointerleave'] as const) on(anchor, end, (e) => e.pointerType !== 'mouse' && !held && clearTimeout(timer));
    // Capture, so letting go after reading the tip doesn't press the button.
    anchor.addEventListener('click', (e) => {
      if (held) {
        e.preventDefault();
        e.stopImmediatePropagation();
      } else hide();
      held = false;
    }, { capture: true, signal: off.signal });
  } else on(anchor, 'click', show);
  document.addEventListener('pointerdown', (e) => {
    const t = e.target as Node;
    if (!anchor.contains(t) && !tip.contains(t)) hide();
  }, { signal: off.signal });
  document.addEventListener('scroll', hide, { capture: true, passive: true, signal: off.signal });
  // Esc closes the tip, not the dialog it is in.
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || !isOpen()) return;
    e.preventDefault();
    e.stopPropagation();
    hide();
  }, { capture: true, signal: off.signal });
  return () => {
    hide();
    off.abort();
  };
}
