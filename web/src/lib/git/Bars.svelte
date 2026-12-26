<script lang="ts">
  // Twelve weeks of commits as small bars, oldest first.
  import { plural } from './people';
  let { weeks }: { weeks: number[] } = $props();
  const max = $derived(Math.max(1, ...weeks));
  const sum = $derived(weeks.reduce((a, b) => a + b, 0));
</script>

<span class="bars" role="img" aria-label="{plural(sum, 'commit')} in the last 12 weeks" title="{plural(sum, 'commit')} in the last 12 weeks">
  {#each weeks as n, i (i)}<i style:height="{n ? 3 + (n / max) * 15 : 1}px" class:nil={!n}></i>{/each}
</span>

<style>
  .bars { display: inline-flex; align-items: flex-end; gap: 2px; height: 18px; }
  i { width: 4px; border-radius: 1px; background: var(--accent); }
  .nil { background: var(--border-strong); }
</style>
