<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  import { attachTip } from './tip';

  interface Props extends HTMLButtonAttributes {
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger';
    size?: 'sm' | 'md' | 'lg';
    icon?: Snippet;
    children?: Snippet;
  }
  let { variant = 'secondary', size = 'md', icon, children, class: cls = '', disabled, title, onclick, ...rest }: Props = $props();
  // Why it can't be pressed. A really disabled button can't be focused or
  // tapped, so this one stays reachable, does nothing, and says why.
  const why = $derived(disabled && title ? title : null);
  let btn: HTMLButtonElement;
  let tip = $state<HTMLElement>();
  const id = $props.id();
  $effect(() => (tip ? attachTip(btn, tip) : undefined));
</script>

<button
  bind:this={btn} class="btn {variant} {size} {cls}" class:icon-only={!children} {...rest}
  disabled={disabled && !why} title={why ? undefined : title}
  aria-disabled={why ? 'true' : undefined} aria-describedby={why ? id : rest['aria-describedby']}
  onclick={why ? (e) => e.preventDefault() : onclick}
>
  {#if icon}<span class="ico" aria-hidden="true">{@render icon()}</span>{/if}
  {#if children}<span>{@render children()}</span>{/if}
</button>
{#if why}<span bind:this={tip} {id} class="c-tip" role="tooltip" popover="manual">{why}</span>{/if}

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
  .ico { display: inline-flex; }
  .ico :global(svg) { width: 1.1em; height: 1.1em; }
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
  .danger:hover:not(:disabled, [aria-disabled]) { background: var(--bad-soft); }
</style>
