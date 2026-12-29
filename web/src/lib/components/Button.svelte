<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  import { attachTip } from './tip';

  interface Props extends HTMLButtonAttributes {
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger';
    size?: 'sm' | 'md' | 'lg';
    icon?: Snippet;
    children?: Snippet;
    /** Icon only: what it does, as its tip and its name (docs/WORDING.md, Icons). Give a row's button an aria-label that says which row, too. */
    label?: string;
    /** Working on it: the icon turns, and it can't be pressed. */
    busy?: boolean;
  }
  // type: a plain button unless it says "submit". A browser takes a button in a
  // form for its submit button otherwise, so Enter in a field pressed Cancel.
  let { variant = 'secondary', size = 'md', type = 'button', icon, children, label, busy = false, class: cls = '', disabled, title, onclick, ...rest }: Props = $props();
  // A really disabled button can't be focused or tapped. One that has something
  // to say (what its icon means, why it can't be pressed) stays reachable and
  // does nothing.
  const off = $derived(disabled || busy);
  const soft = $derived(!!off && !!(title || label));
  const why = $derived(title && (soft || label) ? title : null);
  let btn: HTMLButtonElement;
  let tip = $state<HTMLElement>();
  const id = $props.id();
  $effect(() => (tip ? attachTip(btn, tip, !!label && !soft) : undefined));
</script>

<button
  bind:this={btn} {type} class="btn {variant} {size} {cls}" class:icon-only={!children} class:busy aria-label={label} {...rest}
  disabled={off && !soft} title={why ? undefined : title}
  aria-disabled={soft ? 'true' : undefined} aria-busy={busy || undefined} aria-describedby={why ? id : rest['aria-describedby']}
  onclick={soft ? (e) => e.preventDefault() : onclick}
>
  {#if icon}<span class="ico" aria-hidden="true">{@render icon()}</span>{/if}
  {#if children}<span>{@render children()}</span>{/if}
</button>
{#if label || why}<span bind:this={tip} class="c-tip" role="tooltip" popover="manual">{#if label}<span>{label}</span>{/if}{#if why}<span {id} class:more={label}>{why}</span>{/if}</span>{/if}

<style>
  .btn {
    display: inline-flex; align-items: center; justify-content: center; gap: var(--space-2);
    border: 1px solid transparent; border-radius: var(--radius-sm);
    font-weight: 600; white-space: nowrap; line-height: 1;
    transition: background var(--dur-1) var(--ease), border-color var(--dur-1) var(--ease),
      transform var(--dur-1) var(--ease), box-shadow var(--dur-2) var(--ease);
  }
  .btn:active:not(:disabled, [aria-disabled]) { transform: scale(0.97); }
  .btn:is(:disabled, [aria-disabled]) { opacity: 0.5; cursor: not-allowed; }
  .sm { min-height: 32px; padding: 5px 11px; font-size: 0.867rem; }
  .md { min-height: 38px; padding: 8px 14px; font-size: 0.934rem; }
  .lg { min-height: 46px; padding: 10px 20px; font-size: 1rem; }
  .icon-only.sm { width: 32px; padding: 0; }
  .icon-only.md { width: 38px; padding: 0; }
  .icon-only.lg { width: 46px; padding: 0; }
  .icon-only { -webkit-touch-callout: none; user-select: none; }
  /* A finger needs more to hit than the eye needs to see. */
  @media (pointer: coarse) { .icon-only.sm { width: 40px; min-height: 40px; } }
  .busy .ico { animation: spin 1.1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .busy .ico { animation: none; } }
  .more { display: block; color: var(--text-muted); }
  .ico { display: inline-flex; }
  .ico :global(svg) { width: 1.1em; height: 1.1em; }
  .icon-only .ico :global(svg) { width: 1.25em; height: 1.25em; }
  .lg .ico :global(svg) { width: 1.25em; height: 1.25em; }

  .primary {
    background: var(--accent); border-color: var(--accent); color: var(--on-accent);
  }
  .primary:hover:not(:disabled, [aria-disabled]) { background: color-mix(in oklab, var(--accent) 88%, white); }
  .secondary { background: var(--surface-2); border-color: var(--border-strong); color: var(--text); }
  .secondary:hover:not(:disabled, [aria-disabled]) { background: var(--surface-3); }
  .ghost { background: transparent; color: var(--text-muted); }
  .ghost:hover:not(:disabled, [aria-disabled]) { background: var(--hover); color: var(--text); }
  /* Destructive actions never look like the main action (PLAN §4.1.6). */
  .danger { background: transparent; border-color: color-mix(in oklab, var(--bad) 55%, transparent); color: var(--bad); }
  .danger.icon-only { border-color: transparent; }
  .danger:hover:not(:disabled, [aria-disabled]) { background: var(--bad-soft); }
</style>
