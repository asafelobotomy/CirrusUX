<script lang="ts" module>
  import type { Tone } from './people';
  export interface Choice { value: string; label: string; hint: string; tone?: Tone }
</script>

<script lang="ts">
  // A few cards to pick one from: a role, or how much of an area.
  import LevelMark from './LevelMark.svelte';
  let { value, options, label, pick, min = '150px' }: { value: string; options: Choice[]; label: string; pick: (v: string) => void; min?: string } = $props();
</script>

<div class="grid" role="radiogroup" aria-label={label} style:--w={min}>
  {#each options as o (o.value)}
    <button type="button" role="radio" aria-checked={o.value === value} class:on={o.value === value} onclick={() => pick(o.value)}>
      {#if o.tone}<LevelMark tone={o.tone} />{/if}
      <span><strong>{o.label}</strong><small>{o.hint}</small></span>
    </button>
  {/each}
</div>

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(var(--w), 100%), 1fr)); gap: 8px; }
  button { display: flex; align-items: flex-start; gap: 10px; min-height: 60px; padding: 11px 13px; text-align: left; border-radius: 12px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text); }
  button:hover { border-color: var(--border-strong); }
  .on { border-color: var(--accent); box-shadow: inset 0 0 0 1px var(--accent); }
  button > :global(span:first-child:not(:last-child)) { margin-top: 3px; }
  button > span:last-child { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  strong { font-size: 0.9rem; font-weight: 600; }
  small { font-size: 0.834rem; line-height: 1.4; color: var(--text-muted); }
</style>
