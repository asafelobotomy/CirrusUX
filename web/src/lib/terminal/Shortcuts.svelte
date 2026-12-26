<script lang="ts">
  // The page's shortcuts, each changed by pressing the keys wanted.
  import Button from '../components/Button.svelte';
  import { settings } from '../state/settings.svelte';
  import { combo, keysOf, refuse, SHORTCUTS, type Shortcut } from './keys';
  let picking = $state<Shortcut | null>(null);
  let error = $state('');
  const own = $derived(settings.terminal.keys);
  const keys = $derived(keysOf(own));

  function choose(id: Shortcut): void {
    picking = picking === id ? null : id;
    error = '';
  }
  function press(e: KeyboardEvent): void {
    if (!picking) return;
    e.preventDefault();
    e.stopPropagation();
    const c = combo(e);
    if (!c) return;
    if (c === 'Esc') return choose(picking);
    if (c === 'Backspace') settings.terminal.keys = { ...own, [picking]: '' };
    else {
      error = refuse(c, picking, own);
      if (error) return;
      settings.terminal.keys = { ...own, [picking]: c };
    }
    picking = null;
  }
</script>

<svelte:window onkeydowncapture={press} />
<p class="muted c-small">Click one, then press the new keys. Backspace leaves it without any. Every other key goes to the shell.</p>
<dl>
  {#each SHORTCUTS as s (s.id)}
    <dt>{s.name}</dt>
    <dd><button type="button" class:on={picking === s.id} aria-label="{s.name}: {keys[s.id] || 'none'}. Change" onclick={() => choose(s.id)} onblur={() => (picking = null)}>
      {#if picking === s.id}Press keys…{:else if keys[s.id]}<kbd>{keys[s.id]}</kbd>{:else}None{/if}
    </button></dd>
  {/each}
</dl>
{#if error}<p class="c-bad c-small" role="alert">{error}</p>{/if}
{#if Object.keys(own).length}<div><Button size="sm" onclick={() => (settings.terminal.keys = {})}>Reset shortcuts</Button></div>{/if}

<style>
  dl { display: grid; grid-template-columns: 1fr auto; align-items: center; gap: 2px 12px; margin: 0; font-size: 0.9rem; }
  dd { margin: 0; text-align: right; }
  dd button { min-height: 34px; padding: 0 8px; border: 1px solid transparent; border-radius: 8px; background: none; color: var(--text-muted); font-size: 0.867rem; }
  dd button:hover { background: var(--hover); }
  dd button.on { border-color: var(--accent); color: var(--text); }
</style>
