<script lang="ts">
  // What is in the open folder, as rows or as tiles.
  import { fmtBytes, fmtNum } from '../format';
  import { clock, fmtDay, fmtDayTime } from '../time.svelte';
  import { ArrowDown, ArrowUp, Lock } from '../icons';
  import Thumb from './Thumb.svelte';
  import { mediaOf } from './media';
  import { join, rwx, sorted, toSub, type Entry, type Sort } from './files';
  let { path, entries, picked = $bindable(), grid = false, counting, show }: { path: string; entries: Entry[]; picked: string[]; grid?: boolean; /** Folder sizes are on their way. */ counting: boolean; /** Shows or plays a file. */ show: (name: string) => void } = $props();
  let by = $state<Sort>('name');
  let down = $state(false);
  const rows = $derived(sorted(entries, by, down));
  const free = $derived(entries.filter((e) => !e.locked).map((e) => e.name));
  const when = (iso: string) => {
    const d = new Date(iso);
    const days = (clock.now - d.getTime()) / 86_400_000;
    return days < 7 && days > -1 ? fmtDayTime(d) : days < 300 ? fmtDay(d) : `${fmtDay(d)} ${d.getFullYear()}`;
  };
  const sort = (s: Sort) => { if (by === s) down = !down; else { by = s; down = s !== 'name'; } };
  const much = (e: Entry) => (e.type !== 'folder' ? fmtBytes(e.size, true, true) : e.held ? (e.held.more ? 'over ' : '') + fmtBytes(e.size, true, true) : counting ? '…' : '–');
  const held = (e: Entry) => (e.held ? `${fmtNum(e.held.files)} ${e.held.files === 1 ? 'file' : 'files'}${e.held.more ? ' counted so far' : ''}` : undefined);
  const href = (e: Entry) => '#/file-manager/' + toSub(join(path, e.name));
</script>

{#snippet name(e: Entry)}
  {#if e.type === 'folder'}<a href={href(e)}>{e.name}</a>{:else if mediaOf(e)}<button class="open" onclick={() => show(e.name)}>{e.name}</button>{:else}<label for="f-{e.name}">{e.name}</label>{/if}
{/snippet}
{#snippet pic(e: Entry)}
  <!-- The name below does the same, so this is only for a pointer. -->
  {#if mediaOf(e)}<button class="pic" tabindex="-1" aria-hidden="true" onclick={() => show(e.name)}><Thumb entry={e} path={join(path, e.name)} size={30} /></button>
  {:else if e.type === 'folder'}<a class="pic" tabindex="-1" aria-hidden="true" href={href(e)}><Thumb entry={e} path={join(path, e.name)} size={30} /></a>
  {:else}<label class="pic" for="f-{e.name}"><Thumb entry={e} path={join(path, e.name)} size={30} /></label>{/if}
{/snippet}
{#snippet tick(e: Entry)}
  {#if e.locked}<span class="lock" title={e.locked}><Lock size={14} /><span class="sr-only">Locked. {e.locked}</span></span>
  {:else}<input id="f-{e.name}" type="checkbox" value={e.name} bind:group={picked} aria-label="Select {e.name}" />{/if}
{/snippet}

{#if grid}
  <ul class="grid">
    {#each rows as e (e.name)}
      <li class:on={picked.includes(e.name)}>{@render tick(e)}{@render pic(e)}<span class="nm">{@render name(e)}</span><small title={held(e)}>{e.type === 'folder' && !e.held && !counting ? 'Folder' : much(e)}</small></li>
    {/each}
  </ul>
{:else}
  <div class="c-scroll">
    <table class="c-table" style:--min-table="600px">
      <thead><tr>
        <th scope="col" class="t"><input type="checkbox" aria-label="Select all" disabled={!free.length} checked={!!free.length && picked.length === free.length} indeterminate={picked.length > 0 && picked.length < free.length} onchange={(e) => (picked = e.currentTarget.checked ? free : [])} /></th>
        {#each [['name', 'Name'], ['size', 'Size'], ['modified', 'Changed']] as [k, label]}
          <th scope="col" aria-sort={by === k ? (down ? 'descending' : 'ascending') : undefined}><button onclick={() => sort(k as Sort)}>{label}{#if by === k}{#if down}<ArrowDown size={12} />{:else}<ArrowUp size={12} />{/if}{/if}</button></th>
        {/each}
        <th scope="col">Owner</th><th scope="col">Permissions</th>
      </tr></thead>
      <tbody>
        {#each rows as e (e.name)}
          <tr class:on={picked.includes(e.name)}>
            <td class="t">{@render tick(e)}</td>
            <th scope="row"><span class="n"><Thumb entry={e} path={join(path, e.name)} small />{@render name(e)}</span></th>
            <td class="mono" title={held(e)}>{much(e)}</td>
            <td class="nowrap">{when(e.modified)}</td>
            <td class="mono">{e.owner}</td>
            <td class="mono" title={e.mode}>{rwx(e.mode)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .t { width: 34px; }
  input { width: 17px; height: 17px; accent-color: var(--accent); vertical-align: middle; }
  .lock { color: var(--text-faint); display: inline-flex; }
  thead button { display: inline-flex; align-items: center; gap: 4px; padding: 0; border: 0; background: none; color: inherit; font: inherit; }
  thead button:hover { color: var(--text); }
  .n { display: flex; align-items: center; gap: 10px; overflow-wrap: anywhere; }
  .n a, .nm a { color: var(--text); text-decoration: none; }
  .open { padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: inherit; overflow-wrap: anywhere; cursor: pointer; }
  .pic { display: block; width: 100%; padding: 0; border: 0; background: none; color: inherit; }
  .open:hover, a:hover { text-decoration: underline; }
  td.mono { font-size: 0.834rem; white-space: nowrap; }
  .nowrap { white-space: nowrap; }
  tr.on > * { background: var(--accent-soft); }
  .grid { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 10px; }
  .grid li { position: relative; display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 10px 10px 12px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); text-align: center; }
  .grid li.on { border-color: var(--accent); background: var(--accent-soft); }
  .grid li > :is(input, .lock) { position: absolute; z-index: 1; top: 9px; left: 9px; }
  .nm { font-size: 0.867rem; font-weight: 600; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  small { color: var(--text-muted); font-size: 0.8rem; }
</style>
