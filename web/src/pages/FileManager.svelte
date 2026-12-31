<script lang="ts">
  import { untrack } from 'svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import DriveCards from '../lib/files/DriveCards.svelte';
  import DeletedFiles from '../lib/files/DeletedFiles.svelte';
  import Drawer from '../lib/components/Drawer.svelte';
  import Menu, { type MenuItem } from '../lib/components/Menu.svelte';
  import ClashDialog from '../lib/files/ClashDialog.svelte';
  import FolderDialog from '../lib/files/FolderDialog.svelte';
  import SidePanel, { type Tab } from '../lib/files/SidePanel.svelte';
  import FileTable from '../lib/files/FileTable.svelte';
  import NameDialog from '../lib/files/NameDialog.svelte';
  import Viewer from '../lib/files/Viewer.svelte';
  import Uploads from '../lib/files/Uploads.svelte';
  import { panelTransfers, serverTransfers } from '../lib/files/api';
  import { fromSub, join, sumOf, toSub, trail, withSizes, type Entry, type Size } from '../lib/files/files';
  import { forPage, withCtrl } from '../lib/files/keys';
  import { mediaOf } from '../lib/files/media';
  import { moves, paste, rename, send as put, take, thingsOf, upload } from '../lib/files/moves.svelte';
  import { merged, type Transfer } from '../lib/files/transfers';
  import { download, fixed, fm, hidden, loadPlaces, makeFolder, openFolder, permit, picked, reload, remove, show as openAt, sortBy, stopCounting } from '../lib/files/manager.svelte';
  import { fmtBytes, fmtNum } from '../lib/format';
  import { has, mode } from '../lib/api.svelte';
  import { power } from '../lib/state/power.svelte';
  import { settings } from '../lib/state/settings.svelte';
  import { go, toast, ui } from '../lib/state/ui.svelte';
  import { ChevronRight, ClipboardPaste, Copy, Download, FolderPlus, Info, Move, PanelRight, Pencil, Play, Plus, RefreshCw, Scissors, Search, Trash2, Upload, X } from '../lib/icons';

  const on = $derived(has('files'));
  const awake = $derived(!mode.live || power.state === 'awake');
  const deletedOpen = $derived(ui.sub === '~deleted');
  const path = $derived(deletedOpen ? '' : fromSub(ui.sub) || (fm.places?.drives[0]?.path ?? ''));
  const entries = $derived(withSizes(fm.list?.entries ?? [], fm.sizes));
  const pick = $derived(picked());
  const chosen = $derived(entries.filter((e) => fm.picked.includes(e.name)));
  const why = $derived(fixed());
  const names = $derived(fm.list?.entries.map((e) => e.name) ?? []);
  const say = (n: Size) => (n.more && fm.counting ? 'counting…' : (n.more ? 'over ' : '') + fmtBytes(n.size, true, true));
  // A search shows some of the folder, so it is what is shown that adds up.
  const all = $derived(fm.match || !fm.sizes ? sumOf(entries) : fm.sizes.total);
  const drive = $derived(fm.places?.drives.filter((d) => path === d.path || path.startsWith(d.path + '/')).sort((a, b) => b.path.length - a.path.length)[0]);

  let viewing = $state('');
  let over = $state(false);
  let newFolder = $state(false);
  let way = $state<'copy' | 'move' | ''>('');
  let menuAt = $state<{ x: number; y: number } | null>(null);
  let tab = $state<Tab>('details');
  // Beside the files where there is room, over them where there isn't.
  let drawer = $state(false);
  const wide = $derived(ui.device === 'desktop');
  const side = $derived(wide && settings.files.side);
  const grid = $derived(settings.files.grid);
  const clip = $derived(moves.clip);
  let input = $state<HTMLInputElement>()!;
  let history = $state<Transfer[]>([]);

  $effect(() => {
    if (!on || !awake) return;
    void loadPlaces();
    Promise.all([serverTransfers().catch(() => []), panelTransfers().catch(() => [])]).then((l) => (history = merged(...l)));
  });
  $effect(() => {
    if (!on || !awake || !path) return;
    fm.match = '';
    viewing = '';
    drawer = false;
    // The order is read when the folder is asked for; a change of order is
    // sortBy's to act on, not a reason to open the folder again.
    untrack(() => void openFolder(path));
  });
  $effect(() => stopCounting);
  let timer = 0;
  function search(): void {
    clearTimeout(timer);
    timer = setTimeout(() => void openFolder(path, fm.match), 300);
  }

  function drop(e: DragEvent): void {
    e.preventDefault();
    over = false;
    if (why || !e.dataTransfer) return;
    const items = [...e.dataTransfer.items].filter((i) => i.kind === 'file');
    const files = items.filter((i) => !i.webkitGetAsEntry()?.isDirectory).map((i) => i.getAsFile()).filter((f) => !!f);
    if (files.length < items.length) toast("Folders can't be uploaded. Make the folder here, then drop its files in.", 'warn');
    void upload(files);
  }

  function open(e: Entry): void {
    if (e.type === 'folder') return openAt(join(path, e.name));
    // Only pictures, films and songs open in the page: say so, and offer the file.
    if (!mediaOf(e)) return e.type === 'file' && !e.locked ? toast(`${e.name} can't be shown here. Download it to open it.`, 'info', { label: 'Download', run: () => download(e) }) : undefined;
    if (mode.live) viewing = e.name;
    else toast("Sample files can't be opened", 'info');
  }
  const openName = (n: string) => { const e = entries.find((x) => x.name === n); if (e) open(e); };
  // A folder with more than fit: what isn't shown, and why it comes first.
  const more = $derived(hidden());
  const FIRST = { name: ['first by name', 'last by name'], size: ['smallest', 'largest'], modified: ['oldest', 'newest'] };
  function selectAll(): void {
    fm.picked = entries.filter((e) => !e.locked).map((e) => e.name);
    if (more) toast(`Selected the ${fmtNum(fm.picked.length)} shown. ${fmtNum(more)} more are in this folder: sort or search to reach them.`, 'info');
  }
  function details(): void {
    if (wide) settings.files.side = !settings.files.side;
    else drawer = true;
  }

  const forPicked = $derived.by((): MenuItem[] => {
    const off = { disabled: !!why || fm.busy, title: why || undefined };
    const one = pick.length === 1 ? pick[0] : null;
    return [
      ...(one && (one.type === 'folder' || mediaOf(one)) ? [{ label: 'Open', icon: Play, keys: 'Enter', run: () => open(one) }] : []),
      ...(one?.type === 'file' ? [{ label: 'Download', icon: Download, run: () => download(one) }] : []),
      { label: 'Copy', icon: Copy, keys: withCtrl('C'), ...off, run: () => take(pick, false) },
      { label: 'Cut', icon: Scissors, keys: withCtrl('X'), ...off, run: () => take(pick, true) },
      { label: 'Copy to…', icon: Copy, ...off, run: () => (way = 'copy') },
      { label: 'Move to…', icon: Move, ...off, run: () => (way = 'move') },
      ...(one ? [{ label: 'Rename', icon: Pencil, keys: 'F2', ...off, run: () => (moves.renaming = one.name) }] : []),
      { label: 'Delete…', icon: Trash2, keys: 'Del', danger: true, ...off, run: () => remove(pick) },
      { label: 'Details', icon: Info, run: () => { tab = 'details'; if (!side) details(); } },
    ];
  });
  const forFolder = $derived.by((): MenuItem[] => {
    const off = { disabled: !!why, title: why || undefined };
    return [
      { label: 'Paste', icon: ClipboardPaste, keys: withCtrl('V'), ...off, disabled: !!why || !clip, run: () => void paste() },
      { label: 'New folder', icon: FolderPlus, ...off, run: () => (newFolder = true) },
      { label: 'Upload', icon: Upload, ...off, run: () => input.click() },
      { label: 'Select all', keys: withCtrl('A'), run: selectAll },
      { label: 'Refresh', icon: RefreshCw, run: () => void reload() },
    ];
  });
  function menu(e: MouseEvent): void {
    e.preventDefault();
    const to = { x: e.clientX, y: e.clientY };
    // Letting go of the button would close a menu that is open by then.
    if (e.buttons) addEventListener('pointerup', () => setTimeout(() => (menuAt = to)), { once: true });
    else menuAt = to;
  }

  function keys(e: KeyboardEvent): void {
    if (!on || !fm.list || fm.error || deletedOpen || !forPage(e)) return;
    const hit = (run: () => void) => { e.preventDefault(); run(); };
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey) {
      const k = e.key.toLowerCase();
      if (k === 'a') return hit(selectAll);
      if (why || fm.busy) return;
      // Marked text is copied as text.
      if ((k === 'c' || k === 'x') && pick.length && !getSelection()?.toString()) hit(() => take(pick, k === 'x'));
      if (k === 'v' && clip) hit(() => void paste());
      return;
    }
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'Escape' && fm.picked.length) return hit(() => (fm.picked = []));
    if (e.key === 'Escape' && clip?.cut) return hit(() => (moves.clip = null));
    if (e.key === 'Enter' && pick.length === 1 && !(e.target as Element).closest?.('a, button')) return hit(() => open(pick[0]));
    if (why || fm.busy || !pick.length) return;
    if (e.key === 'F2' && pick.length === 1) hit(() => (moves.renaming = pick[0].name));
    if (e.key === 'Delete') hit(() => remove(pick));
  }

  // The files fill what the window has left below the page's title.
  let body = $state<HTMLElement>();
  let top = $state(0);
  const fit = () => { if (body) top = Math.round(body.getBoundingClientRect().top + scrollY); };
  $effect(() => {
    if (!body) return;
    fit();
    const o = new ResizeObserver(fit);
    o.observe(document.body);
    return () => o.disconnect();
  });
</script>

<svelte:window onkeydown={keys} />

<div class="c-page">
  <PageHead title="File manager" lede={mode.may.files === 'own' ? `The folders on ${mode.server} you may use.` : undefined} info="Deleted things stay in Deleted files until you delete them for good there. Renames, copies, deletes and permission changes can be undone in Activity. App folders and system files are locked: change those from the app's own page." />

  {#if !on}
    <Card title="Off" subtitle="It can read and change files as root, so you have to switch it on.">
      {#snippet actions()}<Button size="sm" onclick={() => go('settings')}>Settings</Button>{/snippet}
      <p class="muted">In Settings, run setup and choose File manager under Pages and apps. If setup can't switch it on, run this on {mode.server} first (it lasts 7 days):</p>
      <CodeLine text="sudo cirrusux-setup panel-setup" label="Copy" wrap />
      <p class="muted">To choose folders or make it view only, see docs/FILES.md.</p>
    </Card>
  {:else if !awake}<NeedsServer what="Files are" />
  {:else if fm.places}
    <div bind:this={body} class="fm" class:side style:--top="{top}px">
      <div class="rail"><DriveCards places={fm.places} open={deletedOpen ? '~deleted' : (drive?.path ?? '')} rail={wide} /></div>
      <div class="mid">
        <Uploads />
        {#if deletedOpen}<div class="scroll"><DeletedFiles list={fm.places.deleted} readOnly={!!fm.places.readOnly} /></div>
        {:else if !fm.places.drives.length}<Card title="No folders to open"><p class="muted">{mode.may.files === 'own' ? "An owner hasn't given you a folder yet." : 'No folders are set for the file manager (docs/FILES.md).'}</p></Card>
        {:else}
          <!-- svelte-ignore a11y_no_static_element_interactions -- dropping is an extra; Upload does the same -->
          <div class="box" class:over ondragover={(e) => { e.preventDefault(); over = !why; }} ondragleave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) over = false; }} ondrop={drop}>
            <div class="c-between">
              <nav class="path mono" aria-label="Folder">{#each trail(drive?.label ?? path, drive?.path ?? path, path) as t, i}{#if i}<ChevronRight size={13} />{/if}<a href="#/file-manager/{toSub(t.path)}" aria-current={t.path === path ? 'page' : undefined}>{t.label}</a>{/each}</nav>
              <div class="c-end">
                <label class="find"><Search size={15} /><input class="c-input" type="search" placeholder="Search this folder" aria-label="Search this folder" bind:value={fm.match} oninput={search} /></label>
                <Segmented label="Show as" bind:value={() => (grid ? 'grid' : 'list'), (v) => (settings.files.grid = v === 'grid')} options={[{ value: 'list', label: 'List' }, { value: 'grid', label: 'Grid' }]} />
                <Button size="sm" variant={side ? 'secondary' : 'ghost'} label={side ? 'Hide sidebar' : 'Show sidebar'} aria-expanded={side || drawer} onclick={details}>{#snippet icon()}<PanelRight />{/snippet}</Button>
              </div>
            </div>
            <div class="c-end">
              {#if pick.length}
                <!-- In place of the folder's buttons, so the list doesn't jump. -->
                <Button size="sm" variant="ghost" label="Clear selection" onclick={() => (fm.picked = [])}>{#snippet icon()}<X />{/snippet}</Button>
                <span class="c-small"><b>{pick.length}{more ? ` of ${fmtNum(fm.list?.total ?? 0)}` : ''} selected</b> · {say(sumOf(chosen))}</span>
                {#if pick.length === 1 && pick[0].type === 'file'}<Button size="sm" variant="ghost" label="Download" onclick={() => download(pick[0])}>{#snippet icon()}<Download />{/snippet}</Button>{/if}
                {#if !why}
                  <Button size="sm" variant="ghost" label="Copy" onclick={() => take(pick, false)}>{#snippet icon()}<Copy />{/snippet}</Button>
                  <Button size="sm" variant="ghost" label="Cut" onclick={() => take(pick, true)}>{#snippet icon()}<Scissors />{/snippet}</Button>
                  {#if pick.length === 1}<Button size="sm" variant="ghost" label="Rename" disabled={fm.busy} onclick={() => (moves.renaming = pick[0].name)}>{#snippet icon()}<Pencil />{/snippet}</Button>{/if}
                  <Button size="sm" variant="ghost" onclick={() => (way = 'copy')}>Copy to…</Button>
                  <Button size="sm" variant="ghost" onclick={() => (way = 'move')}>Move to…</Button>
                  <Button size="sm" variant="danger" label="Delete…" disabled={fm.busy} onclick={() => remove(pick)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
                {/if}
              {:else}
                <Button size="sm" variant={why ? 'secondary' : 'primary'} disabled={!!why} title={why || undefined} onclick={() => input.click()}>{#snippet icon()}<Upload />{/snippet}Upload</Button>
                <Button size="sm" disabled={!!why || fm.busy} title={why || undefined} onclick={() => (newFolder = true)}>{#snippet icon()}<Plus />{/snippet}New folder</Button>
              {/if}
              {#if clip}<Button size="sm" disabled={!!why} title={why || undefined} onclick={() => void paste()}>{#snippet icon()}<ClipboardPaste />{/snippet}Paste {clip.things.length}</Button>{/if}
              {#if !pick.length}<Button size="sm" variant="ghost" label="Refresh" onclick={() => void reload()}>{#snippet icon()}<RefreshCw />{/snippet}</Button>{/if}
            </div>
            <input bind:this={input} type="file" multiple hidden onchange={() => { void upload([...(input.files ?? [])]); input.value = ''; }} />
            {#if fm.error}<p class="c-warn" role="alert">{fm.error}</p>
            {:else if fm.list}
              <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -- Esc does the same, and the menu's items are in the toolbar -->
              <div class="scroll" class:loading={fm.loading} oncontextmenu={(e) => { if (!(e.target as Element).closest('input, [data-row], thead')) { fm.picked = []; menu(e); } }} onclick={(e) => { if (!(e.target as Element).closest('[data-row], thead')) fm.picked = []; }}>
                {#if fm.list.entries.length}<FileTable path={fm.list.path} {entries} bind:picked={fm.picked} {grid} by={fm.by} down={fm.down} sort={sortBy} shownOf={more ? fm.list.total : 0} {selectAll} counting={fm.counting} cut={clip?.cut ? clip.things.map((t) => t.path) : []} renaming={moves.renaming} rename={(f, to) => void rename(f, to)} show={open} {menu} />
                {:else}<div class="c-empty"><FolderPlus size={22} /><p>{fm.match ? `Nothing here has “${fm.match}” in its name.` : 'This folder is empty.'}</p></div>{/if}
              </div>
              <p class="c-small faint">{fm.list.total === 1 ? '1 item' : `${fmtNum(fm.list.total)} items`} · {say(all)}{why ? '' : ' · drop files here to upload'}</p>
              {#if more}<p class="c-small c-warn" role="status">Only {fmtNum(fm.list.entries.length)} of {fmtNum(fm.list.total)} are shown: the {FIRST[fm.list.sort ?? 'name'][fm.list.down ? 1 : 0]}. Sorting and Select all work on those. Sort another way or search to see others.</p>{/if}
            {:else}<p class="muted">Loading…</p>{/if}
          </div>
        {/if}
      </div>
      {#if side && !deletedOpen && fm.list && !fm.error}<aside aria-label="About the selection">{@render panel(true)}</aside>{/if}
    </div>
  {:else if fm.error}<Card tone="warn" title="Couldn't load the drives"><p class="muted">{fm.error}</p><div><Button onclick={() => void loadPlaces()}>Try again</Button></div></Card>
  {:else}<p class="muted">Loading…</p>{/if}
</div>

{#snippet panel(title: boolean)}
  <SidePanel bind:tab {title} list={fm.list!} picked={chosen} {entries} {why} busy={fm.busy} {history} sizes={fm.match ? null : fm.sizes} counting={fm.counting} {permit} show={openName} />
{/snippet}
{#if fm.list}<Drawer bind:open={drawer} title={chosen.length > 1 ? `${chosen.length} selected` : (chosen[0] ?? fm.list.self).name} subtitle={chosen.length ? undefined : 'This folder'}><div class="in">{@render panel(false)}</div></Drawer>{/if}

<Menu label="More" items={pick.length ? forPicked : forFolder} bind:at={menuAt} />
<NameDialog bind:open={newFolder} title="New folder" taken={names} label="Create" done={makeFolder} />
{#if fm.list}<Viewer bind:at={viewing} dir={fm.list.path} list={entries} {download} />{/if}
<FolderDialog bind:way from={path} things={fm.list ? thingsOf(pick) : []} drives={fm.places?.drives ?? []} done={(to, m) => void put(thingsOf(pick), to, m)} />
<ClashDialog />

<style>
  .fm, .mid { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; }
  .box, aside { display: flex; flex-direction: column; gap: var(--space-3); min-width: 0; padding: 16px 18px; background: var(--card-bg, var(--surface)); border: 1px solid var(--border); border-radius: var(--radius-lg); }
  .scroll { min-width: 0; }
  .in { display: flex; flex-direction: column; gap: 14px; padding-top: 12px; }
  /* Each part scrolls by itself, so the toolbar and the sidebar stay in view. */
  @media (min-width: 1100px) {
    .fm { display: grid; grid-template-columns: 210px minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); height: calc(100dvh - var(--top) - 24px); min-height: 480px; }
    .fm.side { grid-template-columns: 210px minmax(0, 1fr) 310px; }
    .rail, aside, .scroll { overflow: auto; }
    .mid { min-height: 0; }
    .box { flex: 1; min-height: 0; }
    .scroll { flex: 1; min-height: 0; }
  }
  .over { outline: 2px dashed var(--accent); outline-offset: 3px; }
  .path { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 7px; font-size: 0.9rem; color: var(--text-faint); min-width: 0; }
  .path a { color: var(--text-muted); text-decoration: none; overflow-wrap: anywhere; }
  .path a:hover { color: var(--text); }
  .path a[aria-current] { color: var(--text); font-weight: 600; }
  .find { position: relative; flex: 1 1 130px; }
  .find :global(svg) { position: absolute; left: 11px; top: 12px; color: var(--text-faint); }
  .find input { padding-left: 33px; }
  .loading { opacity: 0.6; }
</style>
