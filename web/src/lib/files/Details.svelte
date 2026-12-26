<script lang="ts">
  // The sidebar's Details tab: what is picked, or the open folder.
  import CodeLine from '../components/CodeLine.svelte';
  import { fmtBytes, fmtNum } from '../format';
  import { fmtDay, fmtDayTime } from '../time.svelte';
  import EntryIcon from './EntryIcon.svelte';
  import { join, sumOf, typeOf, type Entry, type Listing, type Sizes } from './files';
  import { mediaOf } from './media';
  import Thumb from './Thumb.svelte';
  let { list, picked, entries, sizes, counting, show }: {
    list: Listing; picked: Entry[]; entries: Entry[]; sizes: Sizes | null; counting: boolean; show: (name: string) => void;
  } = $props();
  const about = $derived(picked.length ? picked : [list.self]);
  const one = $derived(about.length === 1 ? about[0] : null);
  const path = $derived(one ? (picked.length ? join(list.path, one.name) : list.path) : '');
  const total = $derived(picked.length ? sumOf(picked) : (sizes?.total ?? sumOf(entries)));
  const folders = $derived((picked.length ? picked : entries).filter((e) => e.type === 'folder').length);
  const size = $derived(folders && total.more && counting ? 'Counting…' : `${total.more ? 'over ' : ''}${fmtBytes(total.size, true, true)}`);
  const day = (iso: string) => { const d = new Date(iso); return `${fmtDay(d)} ${d.getFullYear()}`; };
  const dates = $derived(about.map((e) => e.modified).sort((a, b) => Date.parse(a) - Date.parse(b)));
  const many = $derived([[folders, 'folder', 'folders'], [about.length - folders, 'file', 'files']].filter(([n]) => n).map(([n, a, b]) => `${fmtNum(n as number)} ${n === 1 ? a : b}`).join(', '));
</script>

{#if one && mediaOf(one) && picked.length}
  <button class="pic" aria-label="Open {one.name}" onclick={() => show(one.name)}><Thumb entry={one} {path} size={42} /></button>
{:else if one}<div class="pic"><EntryIcon entry={one} size={42} /></div>{/if}
<dl>
  {#if one}
    <div><dt>Type</dt><dd>{typeOf(one)}</dd></div>
    <div><dt>Size</dt><dd>{size}</dd></div>
    {#if one.type === 'folder'}<div><dt>Holds</dt><dd>{total.more && counting ? 'Counting…' : `${total.more ? 'over ' : ''}${fmtNum(total.files)} ${total.files === 1 ? 'file' : 'files'}`}</dd></div>{/if}
    <div><dt>Changed</dt><dd>{fmtDayTime(new Date(one.modified))} {new Date(one.modified).getFullYear()}</dd></div>
    <div><dt>Owner</dt><dd class="mono">{one.owner}:{one.group}</dd></div>
  {:else}
    <div><dt>Selected</dt><dd>{many}</dd></div>
    <div><dt>Size together</dt><dd>{size}</dd></div>
    <div><dt>Changed</dt><dd>{day(dates[0])}{day(dates[0]) === day(dates[dates.length - 1]) ? '' : ` to ${day(dates[dates.length - 1])}`}</dd></div>
  {/if}
</dl>
{#if one}<div class="c-tight"><h3 class="c-eyebrow">Path</h3><CodeLine text={path} label="Copy path" wrap /></div>
{:else}
  <ul>
    {#each picked as e (e.name)}<li><EntryIcon entry={e} size={15} /><span class="c-grow">{e.name}</span><small>{e.type === 'folder' && !e.held ? '' : fmtBytes(e.size, true, true)}</small></li>{/each}
  </ul>
{/if}

<style>
  .pic { display: grid; place-items: center; width: 100%; min-height: 96px; padding: 8px; border: 0; border-radius: 12px; background: var(--bg); color: inherit; }
  dl { margin: 0; display: flex; flex-direction: column; }
  dl div { display: flex; justify-content: space-between; gap: 14px; padding: 8px 0; border-bottom: 1px solid var(--border); font-size: 0.9rem; }
  dt { flex: none; color: var(--text-muted); }
  dd { margin: 0; text-align: right; overflow-wrap: anywhere; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; font-size: 0.867rem; }
  li { display: flex; align-items: center; gap: 8px; overflow-wrap: anywhere; }
  small { flex: none; color: var(--text-muted); }
</style>
