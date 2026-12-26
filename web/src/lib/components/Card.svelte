<script lang="ts">
  import type { Snippet } from 'svelte';
  import Info from './Info.svelte';
  let { title, subtitle, info, actions, children, pad = true, tone }: {
    title?: string; subtitle?: string; /** A tip after the title (docs/WORDING.md). */ info?: string; actions?: Snippet; children?: Snippet; pad?: boolean;
    /** Tints the border: something to look at, or a card that can destroy things. */
    tone?: 'warn' | 'bad' | 'sleep';
  } = $props();
</script>

<section class="card {tone ?? ''}" class:pad>
  {#if title || actions}
    <header>
      <div class="t">
        {#if title}<h2>{title}{#if info}{' '}<Info text={info} about={title} />{/if}</h2>{/if}
        {#if subtitle}<p>{subtitle}</p>{/if}
      </div>
      {#if actions}<div class="act">{@render actions()}</div>{/if}
    </header>
  {/if}
  {@render children?.()}
</section>

<style>
  .card {
    display: flex; flex-direction: column; gap: var(--space-4); min-width: 0;
    background: var(--card-bg, var(--surface)); border: 1px solid var(--border);
    border-radius: var(--radius-lg); backdrop-filter: var(--card-blur, none);
  }
  .pad { padding: calc(22px * var(--density)); }
  .warn { border-color: color-mix(in oklab, var(--warn) 38%, var(--border)); }
  .bad { border-color: color-mix(in oklab, var(--bad) 38%, var(--border)); }
  .sleep { border-color: color-mix(in oklab, var(--sleep) 38%, var(--border)); }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--space-3) var(--space-4); flex-wrap: wrap; }
  .t { flex: 1 1 240px; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  h2 { font-size: 1.067rem; font-weight: 600; }
  header p { font-size: 0.9rem; color: var(--text-muted); text-wrap: pretty; }
  .act { display: flex; gap: var(--space-2); flex-wrap: wrap; align-items: center; }
</style>
