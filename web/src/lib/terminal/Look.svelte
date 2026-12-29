<script lang="ts">
  // How the terminal looks and behaves, and its shortcuts.
  import Button from '../components/Button.svelte';
  import Drawer from '../components/Drawer.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Toggle from '../components/Toggle.svelte';
  import { activeTheme, effectiveAccent, settings } from '../state/settings.svelte';
  import { SCHEMES, panelScheme } from './schemes';
  import { clampSize, SIZES, TERM_DEFAULTS } from './prefs';
  import Shortcuts from './Shortcuts.svelte';
  let { open = $bindable(false) }: { open?: boolean } = $props();
  const p = $derived(settings.terminal);
  // Saved commands are a person's own work, not a setting: they stay.
  const defaults = () => (settings.terminal = { ...TERM_DEFAULTS, keys: {}, saved: settings.terminal.saved });
  const all = $derived([panelScheme(activeTheme(), effectiveAccent().color), ...SCHEMES]);
</script>

<Drawer bind:open title="Terminal settings">
  <div class="set">
    <h3>Colors</h3>
    <div class="schemes" role="radiogroup" aria-label="Colors">
      {#each all as s (s.id)}
        <button type="button" role="radio" aria-checked={p.scheme === s.id} class:on={p.scheme === s.id} onclick={() => (settings.terminal.scheme = s.id)}>
          <span class="swatch" style="background: {s.theme.background}; color: {s.theme.foreground}" aria-hidden="true"><b style="color: {s.theme.green}">~</b> ls
            <i>{#each ['red', 'yellow', 'green', 'cyan', 'blue', 'magenta'] as const as c (c)}<span style="background: {s.theme[c]}"></span>{/each}</i></span>
          <span>{s.name}</span>
        </button>
      {/each}
    </div>
    <Toggle label="Keep text readable" hint="Adjusts colors too close to the background." bind:checked={settings.terminal.contrast} />

    <h3>Text and cursor</h3>
    <label class="c-field">Text size: {p.size} px
      <input type="range" min={SIZES.min} max={SIZES.max} value={p.size} oninput={(e) => (settings.terminal.size = clampSize(e.currentTarget.valueAsNumber))} /></label>
    <div class="c-between"><Segmented label="Cursor" bind:value={settings.terminal.cursor} options={[{ value: 'block', label: 'Block' }, { value: 'bar', label: 'Bar' }, { value: 'underline', label: 'Underline' }]} /></div>
    <Toggle label="Blinking cursor" bind:checked={settings.terminal.blink} />
    <label class="c-field">Lines kept to scroll back
      <select class="c-input" bind:value={settings.terminal.scrollback}>{#each [1000, 5000, 20_000, 50_000] as n (n)}<option value={n}>{n.toLocaleString('en')}</option>{/each}</select></label>

    <h3>Copy and paste</h3>
    <Toggle label="Ctrl+C copies, Ctrl+V pastes" hint="Ctrl+C still stops a program when nothing is selected." info="In full-screen programs such as vim, Ctrl+V goes to the program. Turn this off to send both keys to the shell every time." bind:checked={settings.terminal.easyCopy} />
    <Toggle label="Copy when selecting" bind:checked={settings.terminal.copySelect} />
    <Toggle label="Ask before pasting several lines" hint="Only when the shell would run them at once." bind:checked={settings.terminal.askPaste} />
    <Toggle label="Let programs copy" hint="Programs such as tmux can fill your clipboard, never read it." bind:checked={settings.terminal.programCopy} />

    <h3>Shortcuts</h3>
    <Shortcuts />

    <div><Button size="sm" onclick={defaults}>Back to defaults</Button></div>
  </div>
</Drawer>

<style>
  .set { display: flex; flex-direction: column; gap: 14px; }
  h3 { margin-top: 14px; font-size: 0.934rem; font-weight: 600; }
  .schemes { display: grid; grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); gap: 8px; }
  .schemes button { display: flex; flex-direction: column; gap: 6px; padding: 5px 5px 7px; border: 1px solid var(--border); border-radius: 11px; background: none; color: var(--text-muted); font-size: 0.8rem; text-align: left; }
  .schemes button:hover { border-color: var(--border-strong); }
  .schemes .on { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); color: var(--text); }
  .swatch { display: block; padding: 7px 8px; border-radius: 7px; font-family: var(--font-mono); font-size: 0.8rem; }
  .swatch i { display: flex; gap: 3px; margin-top: 7px; }
  .swatch i span { width: 10px; height: 10px; border-radius: 3px; }
  input[type='range'] { accent-color: var(--accent); }
</style>
