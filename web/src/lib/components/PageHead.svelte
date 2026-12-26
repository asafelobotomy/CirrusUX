<script lang="ts">
  // How every page opens: its state in one sentence, a line of detail, and
  // the page's main actions.
  import type { Snippet } from 'svelte';
  import Info from './Info.svelte';
  let { title, lede, info, actions, children }: { title: string; lede?: string; /** A tip after the title (docs/WORDING.md). */ info?: string; actions?: Snippet; children?: Snippet } = $props();
</script>

<header class="ph">
  <div class="txt">
    <h1>{title}{#if info}{' '}<Info text={info} about={title} />{/if}</h1>
    {#if children}<p>{@render children()}</p>{:else if lede}<p>{lede}</p>{/if}
  </div>
  {#if actions}<div class="act">{@render actions()}</div>{/if}
</header>

<style>
  .ph { display: flex; justify-content: space-between; align-items: flex-end; gap: 20px; flex-wrap: wrap; }
  .txt { display: flex; flex-direction: column; gap: 8px; flex: 1 1 420px; min-width: 0; }
  h1 { font-size: 1.867rem; font-weight: 700; letter-spacing: -0.02em; line-height: 1.15; text-wrap: balance; overflow-wrap: anywhere; }
  p { color: var(--text-muted); font-size: 1rem; line-height: 1.5; max-width: 68ch; text-wrap: pretty; }
  .act { display: flex; gap: 8px; flex-wrap: wrap; }
  @media (max-width: 639px) { h1 { font-size: 1.6rem; } .txt { flex-basis: 100%; } }
</style>
