<script lang="ts">
  import { live } from '../state/live.svelte';
  import { fmtDayTime } from '../time.svelte';
  import { Undo2 } from '../icons';
  import { toast } from '../state/ui.svelte';
  import { confirmUndo } from '../state/actions';
  import Button from '../components/Button.svelte';
  import CodeText from '../git/CodeText.svelte';
  import { mode } from '../api.svelte';

  let { limit = 0 }: { limit?: number } = $props();
  const entries = $derived(limit ? live.changelog.slice(0, limit) : live.changelog);
</script>

<ol class="cl">
  {#each entries as e}
    <li>
      <span class="when faint num">{fmtDayTime(e.at)}</span>
      <span class="what"><CodeText text={e.what} /> <span class="faint">· {e.who}</span></span>
      {#if mode.live ? e.undoAction : e.undo}
        <Button size="sm" variant="ghost" label="Undo…" title={e.undo} onclick={() => (mode.live && e.undoAction ? confirmUndo(e.undoAction) : toast('Undo asks for confirmation first, then runs (demo)', 'info'))}>{#snippet icon()}<Undo2 />{/snippet}</Button>
      {/if}
    </li>
  {/each}
</ol>

<style>
  .cl { list-style: none; margin: 0; padding: 0; height: 100%; overflow: auto; display: flex; flex-direction: column; }
  li { display: grid; grid-template-columns: 9.5em 1fr auto; gap: var(--space-3); align-items: center; padding: 7px 0; border-bottom: 1px solid var(--border); font-size: 0.87rem; }
  li:last-child { border-bottom: 0; }
  .when { font-size: 0.78rem; }
  @container (max-width: 420px) {
    li { grid-template-columns: 1fr auto; }
    .when { grid-column: 1 / -1; }
  }
</style>
