<script lang="ts">
  import Logo from './Logo.svelte';
  import ServerCard from './ServerCard.svelte';
  import { navRoute, visibleNav, type NavItem } from './nav';
  import { ui } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { countFor } from '../needs';
  import { KeyRound } from '../icons';

  let { collapsed = false }: { collapsed?: boolean } = $props();
  const on = $derived(navRoute(ui.route));
</script>

{#snippet link(n: NavItem)}
  {@const Icon = n.icon}
  {@const count = countFor(n.route)}
  <li>
    <a href="#/{n.route}" class="nav" class:sub={n.sub} class:on={on === n.route} aria-current={on === n.route ? 'page' : undefined} title={collapsed ? n.label : undefined}>
      <Icon size={17} /><span class="lbl">{n.label}</span>
      {#if count}<span class="count" aria-label="{count} waiting">{count}</span>{/if}
    </a>
  </li>
{/snippet}

<nav class="side" class:collapsed aria-label="Pages">
  <a class="brand" href="#/home" aria-label="CirrusUX home"><Logo compact={collapsed} /></a>
  <ServerCard compact={collapsed} />
  {#each visibleNav() as g (g.title)}
    <div class="group" class:last={g.title === 'Panel'}>
      {#if g.title && g.title !== 'Panel'}<span class="c-eyebrow">{g.title}</span>{/if}
      <ul>{#each g.items as n (n.route)}{@render link(n)}{/each}</ul>
    </div>
  {/each}
  <a class="who" href="#/my-sign-in" title="Your own sign-in"><KeyRound size={15} /><span>{mode.live ? `Signed in as ${mode.name || mode.user || 'you'}` : 'Sample data, no server'}</span></a>
</nav>

<style>
  .side {
    position: sticky; top: 0; height: 100dvh; width: 232px; flex: none; overflow-y: auto; scrollbar-width: none;
    display: flex; flex-direction: column; gap: 14px; padding: 18px 12px 14px;
    border-right: 1px solid var(--border); background: var(--card-bg, var(--surface)); backdrop-filter: var(--card-blur, none);
  }
  .brand { padding: 0 8px 2px; }
  .brand:hover { text-decoration: none; }
  .group { display: flex; flex-direction: column; gap: 4px; }
  .group .c-eyebrow { padding: 0 10px; }
  .last { margin-top: auto; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 1px; }
  .nav {
    display: flex; align-items: center; gap: 11px; min-height: 36px; padding: 6px 10px; border-radius: 9px;
    color: var(--text-muted); font-weight: 500; font-size: 0.934rem;
    transition: background var(--dur-1) var(--ease), color var(--dur-1) var(--ease);
  }
  .nav :global(svg) { color: var(--text-faint); flex: none; }
  .nav:hover { background: var(--hover); color: var(--text); text-decoration: none; }
  .nav.on { background: var(--accent-soft); color: var(--text); font-weight: 600; }
  .nav.on :global(svg) { color: var(--accent); }
  .nav.sub { min-height: 32px; padding-left: 30px; font-size: 0.9rem; }
  .count { margin-left: auto; padding: 1px 7px; border-radius: 999px; font-size: 0.767rem; font-weight: 700; color: var(--warn); background: var(--warn-soft); }
  .who { display: flex; align-items: center; gap: 10px; padding: 12px 10px 0; border-top: 1px solid var(--border); font-size: 0.834rem; color: var(--text-muted); }
  .who:hover { color: var(--text); text-decoration: none; }
  .who span { overflow-wrap: anywhere; }
  .who :global(svg) { flex: none; }

  .collapsed { width: 72px; align-items: center; }
  .collapsed .brand { padding: 0; }
  .collapsed .group { width: 100%; align-items: center; }
  .collapsed .c-eyebrow, .collapsed .lbl, .collapsed .who { display: none; }
  .collapsed .nav, .collapsed .nav.sub { position: relative; justify-content: center; padding: 0; width: 44px; min-height: 40px; }
  .collapsed .count { position: absolute; top: 2px; right: 0; font-size: 0.667rem; padding: 0 5px; }
</style>
