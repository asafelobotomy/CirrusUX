<script lang="ts">
  import { onMount } from 'svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import JobList from '../lib/store/JobList.svelte';
  import AppPage from '../lib/store/AppPage.svelte';
  import OwnApp from '../lib/store/OwnApp.svelte';
  import Defaults from '../lib/store/Defaults.svelte';
  import Registries from '../lib/store/Registries.svelte';
  import Sources from '../lib/store/Sources.svelte';
  import * as Icons from '../lib/icons';
  import { can, mode } from '../lib/api.svelte';
  import { clock, fmtAgo } from '../lib/time.svelte';
  import { appKey, BUILT_IN, OWN, needsMessage, sourceLabel } from '../lib/catalogue';
  import { isInstalled, loadCatalogue, store } from '../lib/state/store.svelte';
  import { appSub, checkStore, loadSources } from '../lib/state/cirrusstore.svelte';
  import { go, ui } from '../lib/state/ui.svelte';

  let q = $state('');
  let group = $state('All');
  let checking = $state(false);
  onMount(() => {
    void loadCatalogue();
    void loadSources();
  });
  async function check() {
    checking = true;
    await checkStore();
    checking = false;
  }

  const groups = $derived(['All', ...new Set(store.catalogue.map((a) => a.group))]);
  const words = $derived(q.toLowerCase().split(/\s+/).filter(Boolean));
  const shown = $derived(store.catalogue.filter((a) => (group === 'All' || a.group === group) && words.every((w) => `${a.name} ${a.description} ${a.group}`.toLowerCase().includes(w))));
  const recentJobs = $derived(store.jobs.filter((j) => ['install', 'remove', 'update', 'configure'].includes(j.action) && (j.state === 'running' || (j.finished && clock.now - j.finished.getTime() < 3600_000))));
  const icon = (name: string) => Icons[name as keyof typeof Icons] ?? Icons.Package;
</script>

{#if ui.sub === 'new' || ui.sub.startsWith('new/')}
  {#key ui.sub}<OwnApp />{/key}
{:else if ui.sub}
  <AppPage />
{:else}
  <div class="c-page">
    <PageHead title="CirrusStore" lede="Apps to install on {mode.server}." info="Every app is pinned to an exact version and checked before it runs.">
      {#snippet actions()}{#if can('apps', 'all') && store.host?.ownApps}<Button onclick={() => go('apps', 'new')}>{#snippet icon()}<Icons.Plus />{/snippet}Your own image</Button>{/if}{#if can('apps', 'all')}<Button disabled={checking} title={store.sources.fetched ? `Checked ${fmtAgo(store.sources.fetched)}` : 'Not checked yet'} onclick={check}>{#snippet icon()}<Icons.RefreshCw />{/snippet}{checking ? 'Checking…' : 'Check for new apps'}</Button>{/if}{/snippet}
    </PageHead>

    {#if recentJobs.length}<Card title="Installs and removals"><JobList /></Card>{/if}

    <div class="find">
      <label><Icons.Search size={16} /><input class="c-input" type="search" bind:value={q} placeholder="Search apps" aria-label="Search apps" /></label>
      <Segmented label="Kind" bind:value={group} options={groups.map((g) => ({ value: g, label: g }))} />
    </div>

    {#if !store.catalogue.length}<p class="muted">Loading…</p>
    {:else if !shown.length}<p class="muted">No app matches{q.trim() ? ` “${q.trim()}”` : ''}.</p>{/if}
    <ul class="grid">
      {#each shown as a (appKey(a))}
        {@const Icon = icon(a.icon)}
        {@const off = a.needsVersion || a.unavailable}
        <li>
          <a href="#/apps/{appSub(a.id, a.source)}" class:off={!!off}>
            <span class="top"><IconTile color={off ? 'var(--text-muted)' : a.color} size={40}><Icon /></IconTile><strong>{a.name}</strong>
              {#if a.needsVersion}<Badge tone="warn">Needs {a.needsVersion}</Badge>{:else if a.unavailable}<Badge tone="warn">Not available</Badge>{:else if isInstalled(a.id)}<Badge tone="ok">{#snippet icon()}<Icons.Check size={12} />{/snippet}Installed</Badge>{/if}
            </span>
            <span class="d">{a.needsVersion ? needsMessage(a.needsVersion) : (a.unavailable ?? a.description)}</span>
            <span class="meta">{a.group} · <code>{a.tag}</code>{#if a.source && a.source !== BUILT_IN}{' · '}{a.source === OWN ? 'your own' : `from ${sourceLabel(a.source)}`}{/if}</span>
          </a>
        </li>
      {/each}
    </ul>
    <Defaults />
    <Registries />
    <Sources />
  </div>
{/if}

<style>
  .find { display: flex; gap: 12px; flex-wrap: wrap; }
  .find label { position: relative; flex: 1 1 280px; }
  .find label :global(svg) { position: absolute; left: 13px; top: 13px; color: var(--text-faint); }
  .find input { padding-left: 38px; min-height: 42px; background: var(--surface); }
  .grid { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(280px, 100%), 1fr)); gap: 14px; }
  a { height: 100%; display: flex; flex-direction: column; gap: 12px; padding: 17px; border: 1px solid var(--border); border-radius: 16px; background: var(--surface); color: var(--text); text-decoration: none; transition: border-color var(--dur-1) var(--ease); }
  a:hover { border-color: var(--border-strong); }
  .off { opacity: 0.7; }
  .top { display: flex; align-items: center; gap: 12px; }
  .top strong { flex: 1; min-width: 0; font-weight: 600; overflow-wrap: anywhere; }
  .d { flex: 1; font-size: 0.9rem; line-height: 1.45; color: var(--text-muted); }
  .meta { font-size: 0.834rem; color: var(--text-faint); }
</style>
