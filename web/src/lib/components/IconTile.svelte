<script lang="ts">
  // The tinted square an icon sits on in lists and cards.
  import type { Snippet } from 'svelte';
  type Tone = 'ok' | 'warn' | 'bad' | 'info' | 'sleep' | 'accent' | 'neutral';
  /** color overrides the tone, for an app's own colour. */
  let { tone = 'accent', size = 34, color, children }: { tone?: Tone; size?: number; color?: string; children: Snippet } = $props();
  const c = $derived(color ?? (tone === 'neutral' ? 'var(--text-muted)' : `var(--${tone})`));
</script>

<span class="tile" aria-hidden="true" style="--c: {c}; --s: {size}px">{@render children()}</span>

<style>
  .tile {
    flex: none; display: inline-grid; place-items: center; width: var(--s); height: var(--s); border-radius: calc(var(--s) * 0.3);
    background: color-mix(in oklab, var(--c) 16%, transparent); color: var(--c);
  }
  .tile :global(svg) { width: calc(var(--s) * 0.5); height: calc(var(--s) * 0.5); }
</style>
