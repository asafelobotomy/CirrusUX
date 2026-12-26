<script lang="ts">
  // The keys a phone's keyboard doesn't have.
  import { ArrowDown, ArrowLeft, ArrowUp, ArrowRight, CornerDownLeft } from '../icons';
  import { current, held, screenOf, type } from './sessions.svelte';

  function press(data: string): void {
    const tab = current();
    if (tab?.state === 'open') type(tab, data);
  }
  function arrow(c: 'A' | 'B' | 'C' | 'D'): void {
    const app = screenOf(current()?.key ?? 0)?.term.modes.applicationCursorKeysMode;
    press((app ? '\x1bO' : '\x1b[') + c);
  }
  function hold(k: 'ctrl' | 'alt'): void {
    held[k] = !held[k];
    screenOf(current()?.key ?? 0)?.term.focus(); // the next key is typed there
  }
  // Pressing here must not take the focus: that would hide the keyboard.
  const keep = (e: PointerEvent) => e.preventDefault();
</script>

<div class="row" role="toolbar" aria-label="Keys" tabindex="-1" onpointerdown={keep}>
  <button type="button" onclick={() => press('\x1b')}>Esc</button>
  <button type="button" onclick={() => press('\t')}>Tab</button>
  <button type="button" aria-pressed={held.ctrl} onclick={() => hold('ctrl')}>Ctrl</button>
  <button type="button" aria-pressed={held.alt} onclick={() => hold('alt')}>Alt</button>
  <button type="button" aria-label="Left" onclick={() => arrow('D')}><ArrowLeft size={16} /></button>
  <button type="button" aria-label="Up" onclick={() => arrow('A')}><ArrowUp size={16} /></button>
  <button type="button" aria-label="Down" onclick={() => arrow('B')}><ArrowDown size={16} /></button>
  <button type="button" aria-label="Right" onclick={() => arrow('C')}><ArrowRight size={16} /></button>
  <button type="button" aria-label="Enter" onclick={() => press('\r')}><CornerDownLeft size={16} /></button>
  <button type="button" onclick={() => press('\x03')}>^C</button>
  {#each ['/', '-', '|', '~'] as c (c)}<button type="button" onclick={() => press(c)}>{c}</button>{/each}
</div>

<style>
  .row { display: flex; gap: 6px; overflow-x: auto; scrollbar-width: none; padding: 8px 10px; border-top: 1px solid var(--border); }
  button { flex: none; min-width: 42px; height: 40px; padding: 0 10px; display: grid; place-items: center; border: 1px solid var(--border-strong); border-radius: 9px; background: var(--surface-2); color: var(--text); font-family: var(--font-mono); font-size: 0.867rem; touch-action: manipulation; }
  button[aria-pressed='true'] { background: var(--accent); color: var(--on-accent); border-color: var(--accent); }
</style>
