<script lang="ts">
  // A square a day, a column a week. The figures beside it say the same in
  // words, so the squares are one picture to a screen reader.
  import type { Week } from './people';
  import { plural } from './people';
  import { fmtDay } from '../time.svelte';
  let { weeks, label }: { weeks: Week[]; label: string } = $props();
  let box: HTMLElement;
  // On a narrow screen the newest weeks are what to see first.
  $effect(() => {
    void weeks;
    box.scrollLeft = box.scrollWidth;
  });
</script>

<div class="wrap">
  <div class="scroll" bind:this={box}>
    <div class="map" role="img" aria-label={label}>
      {#each weeks as w, i (i)}
        <div class="wk">
          <span class="mo">{w.month ?? ''}</span>
          {#each w.cells as c, j (j)}
            {#if c}<span class="d l{c.level}" title="{c.n ? plural(c.n, 'commit') : 'No commits'}, {fmtDay(new Date(c.day + 'T12:00:00Z'))}"></span>{:else}<span class="d none"></span>{/if}
          {/each}
        </div>
      {/each}
    </div>
  </div>
  <p class="key" aria-hidden="true">Fewer {#each [0, 1, 2, 3, 4] as l (l)}<span class="d l{l}"></span>{/each} More</p>
</div>

<style>
  .wrap { min-width: 0; display: flex; flex-direction: column; gap: 8px; }
  .scroll { overflow-x: auto; scrollbar-width: thin; }
  .map { display: flex; gap: 3px; width: max-content; }
  .wk { display: flex; flex-direction: column; gap: 3px; width: 11px; }
  .mo { height: 18px; font-size: 0.767rem; color: var(--text-faint); white-space: nowrap; overflow: visible; }
  .d { flex: none; width: 11px; height: 11px; border-radius: 3px; background: var(--surface-3); }
  .none { background: none; }
  .l1 { background: color-mix(in oklab, var(--accent) 32%, var(--surface-3)); }
  .l2 { background: color-mix(in oklab, var(--accent) 52%, var(--surface-3)); }
  .l3 { background: color-mix(in oklab, var(--accent) 76%, var(--surface-3)); }
  .l4 { background: var(--accent); }
  .key { display: flex; justify-content: flex-end; align-items: center; gap: 3px; font-size: 0.767rem; color: var(--text-faint); }
  .key .d:first-of-type { margin-left: 4px; } .key .d:last-of-type { margin-right: 4px; }
</style>
