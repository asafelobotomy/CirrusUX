<script lang="ts">
  import Logo from './Logo.svelte';
  import { crumbs } from './nav';
  import { inside } from './crumbs.svelte';
  import { ui } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { powerLine } from '../state/power.svelte';
  import { ChevronRight, Command, FlaskConical, Search, Sparkles, WifiOff } from '../icons';

  const phone = $derived(ui.device === 'phone');
  const path = $derived(crumbs(ui.route, inside.path));
  const mac = /Mac|iPhone|iPad/.test(navigator.platform);
</script>

<header class="top" class:phone>
  {#if phone}<a href="#/home" class="brand" aria-label="Home"><Logo compact /></a>{/if}
  {#if phone && ui.route === 'home'}
    <div class="server"><strong>{mode.server}</strong><span class="num">{powerLine()}</span></div>
  {:else}
    <nav class="path" aria-label="Where you are">
      {#each path as c, i}
        {@const last = i === path.length - 1}
        {#if !phone || i >= path.length - 2}
          {#if i > 0 && !(phone && i === path.length - 2)}<ChevronRight size={14} />{/if}
          {#if last}<span class="here" aria-current="page">{c.label}</span>{:else if c.href}<a href={c.href}>{c.label}</a>{:else}<span>{c.label}</span>{/if}
        {/if}
      {/each}
    </nav>
  {/if}

  <div class="right">
    {#if mode.offline}
      <span class="tag" title="The gateway is out of reach. Showing the data saved on this device."><WifiOff size={13} />{phone ? 'Offline' : 'Offline, saved data'}</span>
    {/if}
    {#if !mode.live && !phone}
      <span class="tag demo" title="No gateway answered, so the panel shows sample data"><FlaskConical size={13} />Sample data</span>
    {/if}
    {#if !phone}
      <button class="search" onclick={() => (ui.paletteOpen = true)} aria-label="Search or do something">
        <Search size={15} /><span>Search or do something</span><kbd>{#if mac}<Command size={11} />{:else}Ctrl{/if} K</kbd>
      </button>
    {/if}
    <button class="ask" aria-label="Ask {mode.assistant.name}" aria-expanded={ui.assistantOpen} onclick={() => (ui.assistantOpen = !ui.assistantOpen)}><Sparkles size={16} />{#if !phone}Ask{/if}</button>
  </div>
</header>

<style>
  .top {
    position: sticky; top: 0; z-index: 20; display: flex; align-items: center; gap: var(--space-3);
    padding: 12px 32px; min-height: 60px; background: color-mix(in oklab, var(--bg) 88%, transparent);
    backdrop-filter: blur(16px); border-bottom: 1px solid var(--border);
  }
  .top.phone { padding: 10px 16px; min-height: 58px; }
  .path { display: flex; align-items: center; gap: 6px; flex: 1 1 auto; min-width: 0; font-size: 0.9rem; color: var(--text-muted); }
  .path :global(svg) { color: var(--text-faint); flex: none; }
  .path a { color: var(--text-muted); }
  .path a, .path span { white-space: nowrap; }
  .here { color: var(--text); font-weight: 600; overflow: hidden; text-overflow: ellipsis; }
  .server { display: flex; flex-direction: column; min-width: 0; line-height: 1.3; }
  .server strong { font-size: 1.067rem; }
  .server span { font-size: 0.834rem; color: var(--text-muted); }
  .right { margin-left: auto; display: flex; align-items: center; gap: 10px; flex: none; }
  .tag { display: inline-flex; align-items: center; gap: 5px; min-height: 26px; padding: 0 10px; border-radius: 999px; font-size: 0.8rem; font-weight: 600; background: var(--surface-3); white-space: nowrap; }
  .demo { color: var(--warn); background: var(--warn-soft); }
  .search, .ask {
    display: inline-flex; align-items: center; gap: 9px; height: 36px; padding: 0 12px; border-radius: var(--radius-sm);
    border: 1px solid var(--border); background: var(--surface); font-size: 0.9rem;
  }
  .search { min-width: 220px; padding-right: 8px; color: var(--text-faint); }
  .search span { flex: 1; text-align: left; }
  .ask { font-weight: 600; }
  .ask :global(svg) { color: var(--accent); }
  .search:hover, .ask:hover { border-color: var(--border-strong); }
  kbd { display: inline-flex; align-items: center; gap: 2px; font-size: 0.767rem; padding: 2px 6px; border-radius: 6px; border: 1px solid var(--border-strong); color: var(--text-muted); }
  @media (max-width: 1099px) { .top { padding: 12px 24px; } .search { min-width: 0; } .search span, .search kbd { display: none; } .search { padding: 0 10px; } }
  .phone .ask { width: 42px; height: 42px; justify-content: center; padding: 0; }
</style>
