<script lang="ts">
  // Something to know before going on, in a tinted box.
  import type { Snippet } from 'svelte';
  import { Info, TriangleAlert } from '../../lib/icons';
  let { title, tone = 'accent', children }: { title: string; tone?: 'accent' | 'warn' | 'bad'; children?: Snippet } = $props();
</script>

<div class="note {tone}">
  <span class="i" aria-hidden="true">{#if tone === 'bad'}<TriangleAlert size={18} />{:else}<Info size={18} />{/if}</span>
  <div><strong>{title}</strong>{#if children}<div class="b">{@render children()}</div>{/if}</div>
</div>

<style>
  .note { --c: var(--accent); display: flex; gap: 14px; align-items: flex-start; padding: 16px 18px; border-radius: var(--radius); background: color-mix(in oklab, var(--c) 14%, transparent); border: 1px solid color-mix(in oklab, var(--c) 35%, transparent); }
  .warn { --c: var(--warn); } .bad { --c: var(--bad); }
  .i { color: var(--c); display: inline-flex; margin-top: 1px; }
  .note > div { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  strong { font-weight: 600; }
  .b { color: var(--text-muted); font-size: 0.9rem; line-height: 1.5; display: flex; flex-direction: column; gap: 10px; align-items: flex-start; }
</style>
