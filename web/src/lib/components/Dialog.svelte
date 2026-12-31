<script lang="ts">
  import type { Snippet } from 'svelte';

  // Native <dialog>: focus trapping, Escape and the backdrop come for free.
  let {
    open = $bindable(false),
    label,
    wide = false,
    danger = false,
    full = false,
    keep = false,
    children,
  }: { open?: boolean; label: string; wide?: boolean; /** Can't be undone: a red border. */ danger?: boolean; /** Nearly the whole window, for pictures and films. */ full?: boolean; /** Closes only by its own button: what it shows can't be seen again. */ keep?: boolean; children: Snippet } = $props();

  let el: HTMLDialogElement;

  $effect(() => {
    if (open && !el.open) el.showModal();
    if (!open && el.open) el.close();
  });
</script>

<dialog
  bind:this={el}
  class:wide
  class:danger
  class:full
  aria-label={label}
  onclose={() => { if (open && keep) el.showModal(); else open = false; }}
  onclick={(e) => e.target === el && !keep && (open = false)}
>
  {#if open}<div class="inner">{@render children()}</div>{/if}
</dialog>

<style>
  dialog {
    width: min(560px, calc(100vw - 32px)); max-height: calc(100dvh - 48px);
    padding: 0; border: 1px solid var(--border-strong); border-radius: var(--radius-lg);
    background: var(--surface); color: var(--text);
    box-shadow: 0 30px 80px -20px rgb(0 0 0 / 0.55);
  }
  dialog.danger { border-color: color-mix(in oklab, var(--bad) 55%, var(--border)); }
  dialog.wide { width: min(720px, calc(100vw - 32px)); }
  dialog.full { width: calc(100vw - 32px); max-width: 1500px; height: calc(100dvh - 32px); max-height: none; }
  .full .inner { height: 100%; padding: 14px; }
  @media (max-width: 639px) { dialog.full { width: 100vw; max-width: none; height: 100dvh; border: 0; border-radius: 0; } }
  dialog[open] { animation: pop var(--dur-2) var(--ease); }
  dialog::backdrop { background: rgb(5 6 10 / 0.55); backdrop-filter: blur(4px); }
  .inner { padding: 26px; }
  @media (max-width: 639px) { .inner { padding: 20px; } }
  @keyframes pop { from { opacity: 0; transform: translateY(8px) scale(0.98); } }
</style>
