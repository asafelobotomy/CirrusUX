<script lang="ts">
  // Choosing a first app or two from CirrusStore. Installed with their
  // suggested settings on the last step.
  import { onMount } from 'svelte';
  import Card from '../../lib/components/Card.svelte';
  import IconTile from '../../lib/components/IconTile.svelte';
  import * as Icons from '../../lib/icons';
  import { mode } from '../../lib/api.svelte';
  import { appKey, type CatalogueApp } from '../../lib/catalogue';
  import { isInstalled, loadCatalogue, store } from '../../lib/state/store.svelte';
  import { chosenApps, wizard } from '../../lib/setup/wizard.svelte';

  const MAX = 12;
  const FEW = 6;
  onMount(() => void loadCatalogue());

  let q = $state('');
  let group = $state('All');
  let all = $state(false);

  const h = $derived(wizard.view!.server);
  const apps = $derived(store.catalogue.filter((a) => !a.unavailable && !a.needsVersion));
  const groups = $derived(['All', ...new Set(apps.map((a) => a.group))]);
  const looking = $derived(!!q.trim() || group !== 'All');
  const found = $derived(apps.filter((a) => (group === 'All' || a.group === group) && `${a.name} ${a.description}`.toLowerCase().includes(q.trim().toLowerCase())));
  const media = $derived(h?.mediaRoots?.length ? apps.filter((a) => a.volumes.some((v) => v.kind === 'media') && a.group === 'Watch & listen').slice(0, 3) : []);
  const rest = $derived(apps.filter((a) => !media.includes(a)));
  const full = $derived(chosenApps().length >= MAX);
  const icon = (n: string) => Icons[n as keyof typeof Icons] ?? Icons.Package;

  function toggle(a: CatalogueApp) {
    const k = appKey(a);
    // One app comes from one source only.
    wizard.a.apps = wizard.a.apps.includes(k) ? wizard.a.apps.filter((x) => x !== k) : [...wizard.a.apps.filter((x) => !x.endsWith(`/${a.id}`)), k];
  }
</script>

{#snippet pick(a: CatalogueApp)}
  {@const on = wizard.a.apps.includes(appKey(a))}
  {@const have = isInstalled(a.id)}
  {@const Icon = icon(a.icon)}
  <button type="button" class="app" class:on aria-pressed={on} disabled={have || (full && !on)} onclick={() => toggle(a)}>
    <IconTile color={a.color} size={38}><Icon /></IconTile>
    <span class="c-item"><span>{a.name}</span><span>{have ? 'Installed already' : a.description}</span></span>
    {#if on}<span class="tick" aria-hidden="true"><Icons.CircleCheck size={18} /></span>{/if}
  </button>
{/snippet}

<Card title="A first app or two" subtitle="From CirrusStore, with the settings each one suggests. Installs start on the last step, and you can add more any time.">
  {#snippet actions()}<span class="muted c-small" role="status">{chosenApps().length ? `${chosenApps().length} chosen` : 'None chosen'}</span>{/snippet}
  {#if h && !h.apps}
    <p class="muted">CirrusStore isn't set up on {mode.server}: that needs the apps module (docs/INSTALL.md).</p>
  {:else if !apps.length}
    <p class="muted">Loading the catalogue…</p>
  {:else}
    <div class="c-row">
      <label class="search"><Icons.Search size={17} /><input type="search" bind:value={q} aria-label="Search all of CirrusStore" placeholder="Search all {apps.length} apps" /></label>
      <div class="chips" role="group" aria-label="Kind of app">
        {#each groups as g (g)}<button type="button" class:on={group === g} aria-pressed={group === g} onclick={() => (group = g)}>{g}</button>{/each}
      </div>
    </div>
    {#if looking}
      {#if found.length}<div class="c-grid" style="--min: 230px">{#each found as a (appKey(a))}{@render pick(a)}{/each}</div>
      {:else}<p class="muted">No app matches{q.trim() ? ` “${q.trim()}”` : ''}.</p>{/if}
    {:else}
      {#if media.length}
        <div class="c-tight">
          <div class="c-row"><span class="c-eyebrow">Recommended for {mode.server}</span><span class="faint c-small">Because they play what's in {h?.mediaRoots?.[0]}</span></div>
          <div class="c-grid" style="--min: 230px">{#each media as a (appKey(a))}{@render pick(a)}{/each}</div>
        </div>
      {/if}
      <div class="c-tight">
        <span class="c-eyebrow">{media.length ? 'More apps' : 'Apps'}</span>
        <div class="c-grid" style="--min: 230px">{#each all ? rest : rest.slice(0, FEW) as a (appKey(a))}{@render pick(a)}{/each}</div>
      </div>
      {#if rest.length > FEW}<button class="c-link more" onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show all ${apps.length} apps`}</button>{/if}
    {/if}
  {/if}
</Card>

<style>
  .search { display: flex; align-items: center; gap: 10px; flex: 1 1 260px; min-height: 44px; padding: 0 14px; border-radius: var(--radius-sm); border: 1px solid var(--border-strong); background: var(--bg); color: var(--text-muted); }
  .search:focus-within { border-color: var(--accent); }
  .search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--text); }
  .chips { display: flex; gap: 6px; flex-wrap: wrap; }
  .chips button { min-height: 34px; padding: 0 12px; border-radius: 999px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text-muted); font-size: 0.867rem; font-weight: 500; }
  .chips .on { background: var(--accent-soft); border-color: var(--accent); color: var(--text); }
  .app { display: flex; gap: 12px; align-items: center; text-align: left; padding: 12px; border-radius: var(--radius-sm); background: var(--surface-2); border: 1px solid var(--border); box-shadow: 0 0 0 1px transparent; min-width: 0; }
  .app:hover:not(:disabled) { border-color: var(--border-strong); }
  .app.on, .app.on:hover { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .app:disabled { opacity: 0.6; cursor: default; }
  .app .c-item { flex-basis: 0; }
  .tick { color: var(--accent); display: inline-flex; }
  .more { align-self: flex-start; }
</style>
