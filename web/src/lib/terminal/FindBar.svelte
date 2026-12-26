<script lang="ts">
  // Finds text in what a terminal has shown.
  import { ChevronDown, ChevronUp, X } from '../icons';
  import { screenOf, terms } from './sessions.svelte';
  let { onclose }: { onclose: () => void } = $props();
  let q = $state('');
  let regex = $state(false);
  let caseSensitive = $state(false);
  let input: HTMLInputElement;
  $effect(() => input.select());

  const find = (back = false, incremental = false) => screenOf(terms.at)?.find(q, { regex, caseSensitive, incremental }, back);
  $effect(() => { q; regex; caseSensitive; terms.at; find(true, true); });
  $effect(() => () => screenOf(terms.at)?.endFind());

  function keys(e: KeyboardEvent): void {
    if (e.key === 'Escape') onclose();
    else if (e.key === 'Enter') find(!e.shiftKey);
    else return;
    e.preventDefault();
    e.stopPropagation();
  }
</script>

<search class="find">
  <input bind:this={input} bind:value={q} placeholder="Find" aria-label="Find in this terminal" autocapitalize="none" autocomplete="off" spellcheck="false" onkeydown={keys} />
  <span class="n" role="status">{q ? (terms.found.of ? `${terms.found.at || '…'} of ${terms.found.of}` : 'None') : ''}</span>
  <button type="button" aria-pressed={caseSensitive} title="Match case" aria-label="Match case" onclick={() => (caseSensitive = !caseSensitive)}>Aa</button>
  <button type="button" aria-pressed={regex} title="Regular expression" aria-label="Regular expression" onclick={() => (regex = !regex)}>.*</button>
  <button type="button" title="Older (Enter)" aria-label="Older" onclick={() => find(true)}><ChevronUp size={16} /></button>
  <button type="button" title="Newer (Shift+Enter)" aria-label="Newer" onclick={() => find()}><ChevronDown size={16} /></button>
  <button type="button" title="Close (Esc)" aria-label="Close" onclick={onclose}><X size={16} /></button>
</search>

<style>
  .find { position: absolute; z-index: 5; top: 8px; right: 18px; max-width: calc(100% - 28px); display: flex; align-items: center; gap: 2px; padding: 4px; border: 1px solid var(--border-strong); border-radius: 10px; background: var(--surface-2); color: var(--text); box-shadow: 0 12px 30px -12px rgb(0 0 0 / 0.6); }
  input { width: 170px; min-width: 60px; flex: 1; height: 30px; padding: 0 8px; border: 0; background: none; color: inherit; font-family: var(--font-mono); font-size: 0.867rem; }
  .n { color: var(--text-muted); font-size: 0.8rem; white-space: nowrap; padding: 0 6px; font-variant-numeric: tabular-nums; }
  button { flex: none; min-width: 30px; height: 30px; display: grid; place-items: center; border: 0; border-radius: 7px; background: none; color: var(--text-muted); font-family: var(--font-mono); font-size: 0.8rem; }
  button:hover, button[aria-pressed='true'] { background: var(--surface-3); color: var(--text); }
</style>
