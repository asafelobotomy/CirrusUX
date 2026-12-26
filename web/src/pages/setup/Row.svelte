<script lang="ts">
  // One question: its name and what it means on the left, the answer on the right.
  import type { Snippet } from 'svelte';
  let { title, hint, children, last = false }: { title: string; hint?: string; children: Snippet; last?: boolean } = $props();
</script>

<div class="row" class:last>
  <div class="t"><span class="n">{title}</span>{#if hint}<span class="h">{hint}</span>{/if}</div>
  <div class="v">{@render children()}</div>
</div>

<style>
  .row { display: flex; gap: 14px 20px; flex-wrap: wrap; align-items: center; padding: 16px 0; border-bottom: 1px solid var(--border); }
  .row:first-child { padding-top: 0; }
  .last { border-bottom: 0; padding-bottom: 0; }
  .t { display: flex; flex-direction: column; gap: 3px; flex: 1 1 260px; }
  .n { font-weight: 600; }
  .h { color: var(--text-muted); font-size: 0.867rem; line-height: 1.45; text-wrap: pretty; }
</style>
