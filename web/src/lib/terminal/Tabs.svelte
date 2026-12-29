<script lang="ts">
  // One tab per open terminal, with what each program calls itself.
  import { Plus, X } from '../icons';
  import { askClose } from './page.svelte';
  import { select, step, terms, type Tab } from './sessions.svelte';
  let { onnew }: { onnew: () => void } = $props();

  const STATE = { connecting: 'connecting', open: '', lost: 'reconnecting', elsewhere: 'open in another window', ended: 'ended' };
  const name = (t: Tab) => t.title || `${t.user}${t.kind === 'sftp' ? ' · files' : ''}`;

  const atMax = $derived(terms.tabs.filter((t) => t.state !== 'ended').length >= terms.max);

  function keys(e: KeyboardEvent): void {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    step(e.key === 'ArrowRight' ? 1 : -1);
  }
</script>

<div class="tabs">
  <div class="list" role="tablist" aria-label="Terminals" tabindex="-1" onkeydown={keys}>
    {#each terms.tabs as t (t.key)}
      <div class="tab" class:on={t.key === terms.at}>
        <button type="button" role="tab" id="term-tab-{t.key}" aria-selected={t.key === terms.at} aria-controls="term-panel" tabindex={t.key === terms.at || !terms.at ? 0 : -1}
          title="{t.user}, {t.kind === 'sftp' ? 'files' : 'shell'}{STATE[t.state] ? `, ${STATE[t.state]}` : ''}" onclick={() => select(t.key)}
          onauxclick={(e) => { if (e.button === 1) askClose(t); }}>
          <span class="dot {t.state}" class:news={!!t.news}></span>
          <span class="name">{name(t)}</span>
          {#if t.news}<span class="sr">{t.news === 'bell' ? 'the bell rang' : 'new output'}</span>{/if}
          {#if STATE[t.state]}<span class="sr">{STATE[t.state]}</span>{/if}
        </button>
        <button type="button" class="x" aria-label="End {name(t)}" title={t.state === 'ended' ? 'Close' : 'End session'} onclick={() => askClose(t)}><X size={14} /></button>
      </div>
    {/each}
  </div>
  <button type="button" class="add" class:on={!terms.at} aria-label="New terminal" title={atMax ? `${terms.max} are open. End one first.` : 'New terminal'} disabled={atMax} onclick={onnew}><Plus size={16} /></button>
</div>

<style>
  .tabs { display: flex; align-items: center; gap: 4px; min-width: 0; flex: 1 1 240px; }
  .list { display: flex; gap: 4px; min-width: 0; overflow-x: auto; scrollbar-width: none; }
  .tab { display: flex; align-items: center; flex: 0 1 auto; min-width: 92px; max-width: 240px; border-radius: 9px; color: var(--text-muted); }
  .tab:hover { background: var(--hover); }
  .tab.on { background: var(--surface-3); color: var(--text); }
  button { border: 0; background: none; color: inherit; border-radius: 9px; }
  .tab > button:first-child { display: flex; align-items: center; gap: 8px; flex: 1; min-width: 0; height: 34px; padding: 0 2px 0 10px; font-size: 0.867rem; font-weight: 500; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .x, .add { flex: none; display: grid; place-items: center; }
  .x { width: 28px; height: 28px; margin-right: 3px; opacity: 0.7; }
  .x:hover { opacity: 1; background: var(--hover); }
  .add { width: 34px; height: 34px; color: var(--text-muted); }
  .add:hover:not(:disabled), .add.on { background: var(--hover); color: var(--text); }
  .add:disabled { opacity: 0.4; }
  .dot { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--ok); }
  .dot.connecting, .dot.lost { background: var(--warn); }
  .dot.elsewhere, .dot.ended { background: var(--text-faint); }
  .dot.news { box-shadow: 0 0 0 3px color-mix(in oklab, var(--accent) 60%, transparent); background: var(--accent); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
</style>
