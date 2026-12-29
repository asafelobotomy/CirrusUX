<script lang="ts">
  // What is in the open folder, as rows or as tiles. A click picks, Ctrl
  // and Shift pick more, a name or a double click opens.
  import { fmtBytes, fmtNum } from '../format';
  import { clock, fmtDay, fmtDayTime } from '../time.svelte';
  import { ArrowDown, ArrowUp, Lock } from '../icons';
  import NameEdit from './NameEdit.svelte';
  import Thumb from './Thumb.svelte';
  import { mediaOf } from './media';
  import { join, pickBy, rwx, sorted, specialDigit, toSub, type Entry, type Sort } from './files';
  import { forPage } from './keys';
  let { path, entries, picked = $bindable(), grid = false, by, down, sort, shownOf = 0, selectAll, counting, cut, renaming, rename, show, menu }: {
    path: string; entries: Entry[]; picked: string[]; grid?: boolean;
    /** The order, and what a press on a column's title does about it. */
    by: Sort; down: boolean; sort: (s: Sort) => void;
    /** How many the folder holds, when it is more than are shown; else 0. */
    shownOf?: number;
    selectAll: () => void;
    /** Folder sizes are on their way. */
    counting: boolean;
    /** Paths waiting to be moved by a paste. */
    cut: string[];
    /** The name being changed, or ''. */
    renaming: string; rename: (file: string, to: string) => void;
    /** Opens a folder or a file. */
    show: (e: Entry) => void;
    menu: (e: MouseEvent) => void;
  } = $props();
  let last = ''; // where a range starts
  let now = ''; // where the arrow keys are
  let box: HTMLElement;
  const rows = $derived(sorted(entries, by, down));
  const free = $derived(entries.filter((e) => !e.locked).map((e) => e.name));
  const when = (iso: string) => {
    const d = new Date(iso);
    const days = (clock.now - d.getTime()) / 86_400_000;
    return days < 7 && days > -1 ? fmtDayTime(d) : days < 300 ? fmtDay(d) : `${fmtDay(d)} ${d.getFullYear()}`;
  };
  const much = (e: Entry) => (e.type !== 'folder' ? fmtBytes(e.size, true, true) : e.held ? (e.held.more ? 'over ' : '') + fmtBytes(e.size, true, true) : counting ? '…' : '–');
  const held = (e: Entry) => (e.held ? `${fmtNum(e.held.files)} ${e.held.files === 1 ? 'file' : 'files'}${e.held.more ? ' counted so far' : ''}` : undefined);
  const href = (e: Entry) => '#/file-manager/' + toSub(join(path, e.name));

  function click(ev: MouseEvent, e: Entry): void {
    const on = ev.target as Element;
    const more = ev.ctrlKey || ev.metaKey;
    if (e.locked || on.closest('.edit') || (!more && !ev.shiftKey && on.closest('a, button'))) return;
    const tick = !!on.closest('input');
    if (tick && !ev.shiftKey) { last = e.name; return; } // it does that itself
    if (!tick) ev.preventDefault(); // a link would open a new tab
    picked = pickBy(rows.filter((r) => !r.locked).map((r) => r.name), picked, e.name, last, { more: more || tick, range: ev.shiftKey });
    if (!ev.shiftKey) last = e.name;
  }
  function right(ev: MouseEvent, e: Entry): void {
    if (e.locked || (ev.target as Element).closest('.edit')) return;
    if (!picked.includes(e.name)) { picked = [e.name]; last = e.name; }
    ev.stopPropagation();
    menu(ev);
  }
  /** The arrow keys go on from what is picked. */
  function keys(ev: KeyboardEvent): void {
    if (!ev.key.startsWith('Arrow') || !picked.length || ev.ctrlKey || ev.metaKey || ev.altKey || !forPage(ev)) return;
    const items = [...box.querySelectorAll<HTMLElement>('[data-row]')];
    const wide = grid ? items.filter((x) => x.offsetTop === items[0].offsetTop).length : 1;
    const by = { ArrowDown: wide, ArrowUp: -wide, ArrowRight: grid ? 1 : 0, ArrowLeft: grid ? -1 : 0 }[ev.key] ?? 0;
    const at = rows.findIndex((r) => r.name === (picked.includes(now) ? now : picked[picked.length - 1]));
    let to = at + by;
    while (rows[to]?.locked) to += Math.sign(by);
    if (!by || at < 0 || !rows[to]) return;
    ev.preventDefault();
    now = rows[to].name;
    picked = pickBy(rows.filter((r) => !r.locked).map((r) => r.name), picked, now, last, { more: false, range: ev.shiftKey });
    if (!ev.shiftKey) last = now;
    items[to].scrollIntoView({ block: 'nearest' });
  }
</script>

<svelte:window onkeydown={keys} />

{#snippet name(e: Entry)}
  {#if renaming === e.name}<NameEdit name={e.name} folder={e.type === 'folder'} taken={entries.map((x) => x.name).filter((n) => n !== e.name)} done={(to) => rename(join(path, e.name), to)} />
  {:else if e.type === 'folder'}<a href={href(e)}>{e.name}</a>{:else if mediaOf(e)}<button class="open" onclick={() => show(e)}>{e.name}</button>{:else}<span>{e.name}</span>{/if}
{/snippet}
{#snippet pic(e: Entry)}
  <!-- The name below does the same, so this is only for a pointer. -->
  {#if mediaOf(e)}<button class="pic" tabindex="-1" aria-hidden="true" onclick={() => show(e)}><Thumb entry={e} path={join(path, e.name)} size={30} /></button>
  {:else if e.type === 'folder'}<a class="pic" tabindex="-1" aria-hidden="true" href={href(e)}><Thumb entry={e} path={join(path, e.name)} size={30} /></a>
  {:else}<span class="pic"><Thumb entry={e} path={join(path, e.name)} size={30} /></span>{/if}
{/snippet}
{#snippet tick(e: Entry)}
  {#if e.locked}<span class="lock" title={e.locked}><Lock size={14} /><span class="sr-only">Locked. {e.locked}</span></span>
  {:else}<input type="checkbox" value={e.name} bind:group={picked} aria-label="Select {e.name}" />{/if}
{/snippet}

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -- the checkboxes and names do the same with the keyboard -->
<div bind:this={box}>
{#if grid}
  <ul class="grid">
    {#each rows as e (e.name)}
      <li data-row class:on={picked.includes(e.name)} class:cut={cut.includes(join(path, e.name))} onclick={(ev) => click(ev, e)} ondblclick={() => show(e)} oncontextmenu={(ev) => right(ev, e)}>{@render tick(e)}{@render pic(e)}<span class="nm">{@render name(e)}</span><small title={held(e)}>{e.type === 'folder' && !e.held && !counting ? 'Folder' : much(e)}</small></li>
    {/each}
  </ul>
{:else}
  <div class="list">
    <table class="c-table">
      <thead><tr>
        <th scope="col" class="t"><input type="checkbox" aria-label={shownOf ? `Select the ${free.length} shown, of ${shownOf}` : 'Select all'} title={shownOf ? `Selects the ${free.length} shown, of ${shownOf}` : undefined} disabled={!free.length} checked={!!free.length && picked.length === free.length} indeterminate={picked.length > 0 && picked.length < free.length} onchange={(e) => { if (e.currentTarget.checked) selectAll(); else picked = []; }} /></th>
        {#each [['name', 'Name'], ['size', 'Size'], ['modified', 'Changed']] as [k, label]}
          <th scope="col" aria-sort={by === k ? (down ? 'descending' : 'ascending') : undefined}><button type="button" onclick={() => sort(k as Sort)}>{label}{#if by === k}{#if down}<ArrowDown size={12} />{:else}<ArrowUp size={12} />{/if}{/if}</button></th>
        {/each}
        <th scope="col" class="own">Owner</th><th scope="col" class="perm">Permissions</th>
      </tr></thead>
      <tbody>
        {#each rows as e (e.name)}
          <tr data-row class:on={picked.includes(e.name)} class:cut={cut.includes(join(path, e.name))} onclick={(ev) => click(ev, e)} ondblclick={() => show(e)} oncontextmenu={(ev) => right(ev, e)}>
            <td class="t">{@render tick(e)}</td>
            <th scope="row"><span class="n"><Thumb entry={e} path={join(path, e.name)} small />{@render name(e)}</span></th>
            <td class="mono" title={held(e)}>{much(e)}</td>
            <td class="nowrap">{when(e.modified)}</td>
            <td class="mono own">{e.owner}</td>
            <td class="mono perm" title={specialDigit(e.special) + e.mode}>{rwx(e.mode, e.special)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
</div>

<style>
  .cut { opacity: 0.55; }
  tbody tr, .grid li { user-select: none; cursor: default; }
  thead th { position: sticky; top: 0; z-index: 2; background: var(--surface); }
  @media (max-width: 1099px) { .list { overflow-x: auto; } }
  /* Beside the sidebar the list is narrow: the last columns go before any is
     cut off. The sidebar's Details and Permissions tabs have them. */
  .list { container-type: inline-size; }
  table { --min-table: 600px; }
  @container (max-width: 660px) { .perm { display: none; } table { --min-table: 470px; } }
  @container (max-width: 520px) { .own { display: none; } table { --min-table: 380px; } }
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
