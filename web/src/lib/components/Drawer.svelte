<script lang="ts">
  // A panel from the right for a quick change without leaving the page. On a
  // phone it fills the screen. A native <dialog>, so focus and Escape work.
  import type { Snippet } from 'svelte';
  import Button from './Button.svelte';
  import { X } from '../icons';
  let { open = $bindable(false), title, subtitle, icon, footer, children }: {
    open?: boolean; title: string; subtitle?: string; icon?: Snippet; footer?: Snippet; children: Snippet;
  } = $props();
  let el: HTMLDialogElement;
  $effect(() => {
    if (open && !el.open) el.showModal();
    if (!open && el.open) el.close();
  });
</script>

<dialog bind:this={el} aria-label={title} onclose={() => (open = false)} onclick={(e) => e.target === el && (open = false)}>
  {#if open}
    <div class="in">
      <header>
        {@render icon?.()}
        <div class="c-grow"><h2>{title}</h2>{#if subtitle}<p class="muted c-small">{subtitle}</p>{/if}</div>
        <Button variant="ghost" size="sm" aria-label="Close" onclick={() => (open = false)}>{#snippet icon()}<X />{/snippet}</Button>
      </header>
      <div class="body">{@render children()}</div>
      {#if footer}<footer>{@render footer()}</footer>{/if}
    </div>
  {/if}
</dialog>

<style>
  dialog { position: fixed; inset: 0 0 0 auto; width: min(460px, 100vw); max-width: none; height: 100dvh; max-height: none; margin: 0; padding: 0; border: 0; border-left: 1px solid var(--border-strong); background: var(--surface); color: var(--text); }
  dialog[open] { animation: slide var(--dur-2) var(--ease); }
  dialog::backdrop { background: rgb(5 6 10 / 0.55); }
  @keyframes slide { from { transform: translateX(32px); opacity: 0; } }
  @media (prefers-reduced-motion: reduce) { dialog[open] { animation: none; } }
  .in { display: flex; flex-direction: column; height: 100%; }
  header { display: flex; align-items: center; gap: 12px; padding: 16px 20px; border-bottom: 1px solid var(--border); }
  h2 { font-size: 1.067rem; font-weight: 600; overflow-wrap: anywhere; }
  .body { flex: 1; overflow: auto; padding: 4px 20px 20px; }
  footer { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; padding: 14px 20px calc(14px + env(safe-area-inset-bottom)); border-top: 1px solid var(--border); }
</style>
