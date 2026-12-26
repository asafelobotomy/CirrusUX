<script lang="ts" module>
  import type { Component } from 'svelte';
  export interface MenuItem { label: string; icon?: Component; danger?: boolean; disabled?: boolean; title?: string; run: () => void }
</script>

<script lang="ts">
  // The "…" at the end of a row: what else can be done with it. A popover,
  // so a scrolling table can't cut it off.
  import { Ellipsis } from '../icons';
  let { items, label }: { items: MenuItem[]; label: string } = $props();
  let btn: HTMLButtonElement;
  let pop: HTMLElement;
  let open = $state(false);
  const id = $props.id();

  function place(): void {
    const b = btn.getBoundingClientRect();
    pop.style.right = `${Math.max(8, document.documentElement.clientWidth - b.right)}px`;
    const below = innerHeight - b.bottom > pop.offsetHeight + 12;
    pop.style.top = `${below ? b.bottom + 6 : Math.max(8, b.top - pop.offsetHeight - 6)}px`;
  }
  function toggled(e: ToggleEvent): void {
    open = e.newState === 'open';
    if (open) {
      place();
      pop.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus();
    }
  }
  function keys(e: KeyboardEvent): void {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const all = [...pop.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')];
    const i = all.indexOf(document.activeElement as HTMLButtonElement);
    all[(i + (e.key === 'ArrowDown' ? 1 : all.length - 1)) % all.length]?.focus();
  }
</script>

<svelte:window onscrollcapture={() => open && pop.hidePopover()} />
<button bind:this={btn} class="dots" type="button" popovertarget={id} aria-haspopup="menu" aria-expanded={open} aria-label={label} title={label}><Ellipsis size={17} /></button>
<div bind:this={pop} {id} class="menu" popover="auto" role="menu" tabindex="-1" ontoggle={toggled} onkeydown={keys}>
  {#each items as i (i.label)}
    <button type="button" role="menuitem" class:danger={i.danger} disabled={i.disabled} title={i.title} onclick={() => { pop.hidePopover(); i.run(); }}>
      {#if i.icon}<i.icon size={16} />{/if}{i.label}
    </button>
  {/each}
</div>

<style>
  .dots { flex: none; display: inline-grid; place-items: center; width: 32px; height: 32px; border: 0; border-radius: 8px; background: none; color: var(--text-muted); }
  .dots:hover, .dots[aria-expanded='true'] { background: var(--hover); color: var(--text); }
  .menu { position: fixed; inset: auto; margin: 0; padding: 6px; min-width: 190px; border: 1px solid var(--border-strong); border-radius: 12px; background: var(--surface-2); color: var(--text); box-shadow: 0 20px 50px -20px rgb(0 0 0 / 0.6); }
  .menu button { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 36px; padding: 0 10px; border: 0; border-radius: 8px; background: none; color: inherit; font-size: 0.9rem; text-align: left; }
  .menu button:is(:hover, :focus-visible):not(:disabled) { background: var(--surface-3); }
  .menu button:disabled { opacity: 0.5; }
  .menu .danger { color: var(--bad); }
</style>
