<script lang="ts" module>
  export type Tab = 'details' | 'permissions' | 'history';
</script>

<script lang="ts">
  // Everything about what is picked, or about the open folder, in tabs.
  import Details from './Details.svelte';
  import History from './History.svelte';
  import Permissions from './Permissions.svelte';
  import { join, type Entry, type Listing, type Sizes } from './files';
  import type { Transfer } from './transfers';
  let { tab = $bindable(), title = true, list, picked, entries, why, busy, history, sizes, counting, permit, show }: {
    tab: Tab; /** Off in a drawer, which has one. */ title?: boolean;
    list: Listing; picked: Entry[]; entries: Entry[]; why: string; busy: boolean; history: Transfer[]; sizes: Sizes | null; counting: boolean;
    permit: (list: Entry[], mode: string, words: string[]) => void; show: (name: string) => void;
  } = $props();
  const TABS: [Tab, string][] = [['details', 'Details'], ['permissions', 'Permissions'], ['history', 'History']];
  const id = $props.id();
  const about = $derived(picked.length ? picked : [list.self]);
  let bar: HTMLElement;
  function keys(e: KeyboardEvent): void {
    const by = { ArrowRight: 1, ArrowLeft: 2 }[e.key];
    if (!by) return;
    e.preventDefault();
    e.stopPropagation();
    const i = (TABS.findIndex(([t]) => t === tab) + by) % 3;
    tab = TABS[i][0];
    (bar.children[i] as HTMLElement).focus();
  }
</script>

{#if title}<div class="top"><h2>{picked.length > 1 ? `${picked.length} selected` : about[0].name}</h2>{#if !picked.length}<span class="c-small muted">This folder</span>{/if}</div>{/if}
<div bind:this={bar} class="c-tabs" role="tablist" aria-label="About the selection" tabindex="-1" onkeydown={keys}>
  {#each TABS as [t, label] (t)}<button type="button" role="tab" id="{id}-{t}" aria-selected={tab === t} aria-controls="{id}-body" tabindex={tab === t ? 0 : -1} onclick={() => (tab = t)}>{label}</button>{/each}
</div>
<div class="body" id="{id}-body" role="tabpanel" aria-labelledby="{id}-{tab}">
  {#if tab === 'details'}<Details {list} {picked} {entries} {sizes} {counting} {show} />
  {:else if tab === 'permissions'}<Permissions {about} {why} {busy} {permit} />
  {:else}<History path={picked.length > 1 ? '' : picked.length ? join(list.path, picked[0].name) : list.path} {history} />{/if}
</div>

<style>
  .top, .body { flex: none; }
  h2 { font-size: 1.067rem; font-weight: 600; overflow-wrap: anywhere; }
  .body { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
</style>
