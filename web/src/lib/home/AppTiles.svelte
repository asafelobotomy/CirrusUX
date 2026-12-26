<script lang="ts">
  import * as Icons from '../icons';
  import { onMount } from 'svelte';
  import IconTile from '../components/IconTile.svelte';
  import StatusDot from '../components/StatusDot.svelte';
  import { tilesFor } from '../apps';
  import { loadCatalogue, store } from '../state/store.svelte';
  import { live } from '../state/live.svelte';
  import { appState, appUrl, openApp } from '../installed/open';
  import { ui } from '../state/ui.svelte';

  const tiles = $derived(tilesFor(live.containers, store.installed, store.catalogue));
  onMount(() => {
    if (store.installed.length) void loadCatalogue();
  });
</script>

<ul class:phone={ui.device === 'phone'}>
  {#each tiles as a (a.id)}
    {@const Icon = Icons[a.icon as keyof typeof Icons] ?? Icons.Package}
    {@const s = appState(a.id)}
    <li>
      <a href={appUrl(a)} target="_blank" rel="noopener noreferrer" aria-label="{a.name}, {s.word.toLowerCase()}" onclick={(e) => openApp(e, a.name)}>
        <IconTile color={a.color} size={ui.device === 'phone' ? 52 : 38}><Icon /></IconTile>
        <span class="txt"><strong>{a.name}</strong><span class="st"><StatusDot tone={s.tone} />{s.word}</span></span>
        <span class="go"><Icons.ArrowUpRight size={15} /></span>
      </a>
    </li>
  {/each}
</ul>

<style>
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(210px, 100%), 1fr)); gap: 10px; }
  a { display: flex; align-items: center; gap: 12px; padding: 12px; border-radius: 12px; background: var(--surface-2); border: 1px solid var(--border); color: var(--text); }
  a:hover { text-decoration: none; border-color: var(--border-strong); }
  .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  strong { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .st { display: inline-flex; align-items: center; gap: 6px; font-size: 0.834rem; color: var(--text-muted); }
  .st :global(.dot) { width: 7px; height: 7px; }
  .go { color: var(--text-muted); display: inline-flex; }

  .phone { grid-template-columns: repeat(4, 1fr); gap: 12px 6px; }
  .phone a { flex-direction: column; gap: 7px; padding: 0; background: none; border: 0; text-align: center; }
  .phone .txt { width: 100%; align-items: center; }
  .phone strong { max-width: 100%; font-size: 0.8rem; }
  .phone .st { font-size: 0.734rem; }
  .phone .go { display: none; }
</style>
