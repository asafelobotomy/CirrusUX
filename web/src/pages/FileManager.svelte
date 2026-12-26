<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import DriveCards from '../lib/files/DriveCards.svelte';
  import DeletedFiles from '../lib/files/DeletedFiles.svelte';
  import FilePanel from '../lib/files/FilePanel.svelte';
  import FileTable from '../lib/files/FileTable.svelte';
  import MoveDialog from '../lib/files/MoveDialog.svelte';
  import NameDialog from '../lib/files/NameDialog.svelte';
  import Viewer from '../lib/files/Viewer.svelte';
  import Uploads from '../lib/files/Uploads.svelte';
  import { panelTransfers, serverTransfers } from '../lib/files/api';
  import { fromSub, sumOf, toSub, trail, withSizes, type Size } from '../lib/files/files';
  import { merged, type Transfer } from '../lib/files/transfers';
  import { download, fixed, fm, loadPlaces, makeFolder, move, openFolder, permit, picked, reload, remove, rename, send, stopCounting } from '../lib/files/manager.svelte';
  import { fmtBytes } from '../lib/format';
  import { has, mode } from '../lib/api.svelte';
  import { power } from '../lib/state/power.svelte';
  import { go, toast, ui } from '../lib/state/ui.svelte';
  import { ChevronRight, Download, Move, FolderPlus, History, Lock, Pencil, Plus, RefreshCw, RotateCcw, Search, Trash2, Upload } from '../lib/icons';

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
  let grid = $state(false);
  let over = $state(false);
  let newFolder = $state(false);
  let renaming = $state(false);
  let moving = $state(false);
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
    void openFolder(path);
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
    void send(files);
  }
</script>

<div class="c-page">
  <PageHead title="File manager" lede={mode.may.files === 'own' ? `The folders on ${mode.server} you may use.` : `Every drive on ${mode.server}.`} />

  {#if !on}
    <Card title="Off" subtitle="It can read and change files as root, so you have to switch it on.">
      {#snippet actions()}<Button size="sm" onclick={() => go('settings')}>Settings</Button>{/snippet}
      <p class="muted">In Settings, run setup and choose File transfer and File manager under Pages and apps. If setup can't switch it on, run this on {mode.server} first (it lasts 7 days):</p>
      <CodeLine text="sudo cirrusux-setup panel-setup" label="Copy" wrap />
      <p class="muted">To choose folders or make it view only, see docs/FILES.md.</p>
    </Card>
  {:else if !awake}<NeedsServer what="Files are" />
  {:else if fm.places}
    <DriveCards places={fm.places} open={deletedOpen ? '~deleted' : (drive?.path ?? '')} />
    <Uploads />
    {#if deletedOpen}<DeletedFiles list={fm.places.deleted} readOnly={!!fm.places.readOnly} />
    {:else if !fm.places.drives.length}<Card title="No folders to open"><p class="muted">{mode.may.files === 'own' ? "An owner hasn't given you a folder yet." : 'No folders are set for the file manager (docs/FILES.md).'}</p></Card>
    {:else}
      <div class="c-side" style:--side="280px">
        <!-- svelte-ignore a11y_no_static_element_interactions -- dropping is an extra; Upload does the same -->
        <div class="drop" class:over ondragover={(e) => { e.preventDefault(); over = !why; }} ondragleave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) over = false; }} ondrop={drop}>
          <Card>
            <div class="c-between">
              <nav class="way mono" aria-label="Folder">{#each trail(drive?.label ?? path, drive?.path ?? path, path) as t, i}{#if i}<ChevronRight size={13} />{/if}<a href="#/file-manager/{toSub(t.path)}" aria-current={t.path === path ? 'page' : undefined}>{t.label}</a>{/each}</nav>
              <div class="c-end">
                <label class="find"><Search size={15} /><input class="c-input" type="search" placeholder="Search this folder" aria-label="Search this folder" bind:value={fm.match} oninput={search} /></label>
                <Segmented label="Show as" bind:value={() => (grid ? 'grid' : 'list'), (v) => (grid = v === 'grid')} options={[{ value: 'list', label: 'List' }, { value: 'grid', label: 'Grid' }]} />
              </div>
            </div>
            <div class="c-end">
              <Button size="sm" variant="primary" disabled={!!why} title={why || undefined} onclick={() => input.click()}>{#snippet icon()}<Upload />{/snippet}Upload</Button>
              <Button size="sm" disabled={!!why || fm.busy} title={why || undefined} onclick={() => (newFolder = true)}>{#snippet icon()}<Plus />{/snippet}New folder</Button>
              <Button size="sm" variant="ghost" label="Refresh" onclick={() => void reload()}>{#snippet icon()}<RefreshCw />{/snippet}</Button>
              {#if pick.length}
                <span class="c-small picked"><b>{pick.length} picked</b> · {say(sumOf(chosen))}</span>
                {#if pick.length === 1 && pick[0].type === 'file'}<Button size="sm" variant="ghost" label="Download" onclick={() => download(pick[0])}>{#snippet icon()}<Download />{/snippet}</Button>{/if}
                {#if !why}
                  <Button size="sm" variant="ghost" label="Move…" disabled={fm.busy} onclick={() => (moving = true)}>{#snippet icon()}<Move />{/snippet}</Button>
                  {#if pick.length === 1}<Button size="sm" variant="ghost" label="Rename…" disabled={fm.busy} onclick={() => (renaming = true)}>{#snippet icon()}<Pencil />{/snippet}</Button>{/if}
                  <Button size="sm" variant="danger" label="Delete…" disabled={fm.busy} onclick={() => remove(pick)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
                {/if}
              {/if}
            </div>
            <input bind:this={input} type="file" multiple hidden onchange={() => { void send([...(input.files ?? [])]); input.value = ''; }} />
            {#if fm.error}<p class="c-warn" role="alert">{fm.error}</p>
            {:else if fm.list}
              {#if fm.list.entries.length}<div class:loading={fm.loading}><FileTable path={fm.list.path} {entries} bind:picked={fm.picked} {grid} counting={fm.counting} show={(n) => { if (mode.live) viewing = n; else toast("Sample files can't be opened", 'info'); }} /></div>
              {:else}<div class="c-empty"><FolderPlus size={22} /><p>{fm.match ? `Nothing here has “${fm.match}” in its name.` : 'This folder is empty.'}</p></div>{/if}
              <p class="c-small faint">{fm.list.total === 1 ? '1 item' : `${fm.list.total} items`} · {say(all)}{fm.list.total > fm.list.entries.length ? `. The first ${fm.list.entries.length} are shown. Search for the rest` : ''}{why ? '' : ' · drop files here to upload'}</p>
            {:else}<p class="muted">Loading…</p>{/if}
          </Card>
        </div>
        {#if fm.list && !fm.error}<FilePanel list={fm.list} picked={chosen} {why} busy={fm.busy} {history} sizes={fm.match ? null : fm.sizes} counting={fm.counting} {permit} />{/if}
      </div>
    {/if}
    <div class="c-grid" style:--min="240px">
      <p class="c-note"><RotateCcw />Deleted things stay in Deleted files until you empty it.</p>
      <p class="c-note"><History />Moves, renames, deletes and permission changes can be undone.</p>
      <p class="c-note"><Lock />App folders and system files are locked. Change those from the app's own page.</p>
    </div>
  {:else if fm.error}<Card tone="warn" title="Couldn't load the drives"><p class="muted">{fm.error}</p><div><Button onclick={() => void loadPlaces()}>Try again</Button></div></Card>
  {:else}<p class="muted">Loading…</p>{/if}
</div>

<NameDialog bind:open={newFolder} title="New folder" taken={names} label="Create" done={makeFolder} />
{#if pick.length === 1}<NameDialog bind:open={renaming} title="Rename {pick[0].name}" start={pick[0].name} taken={names} label="Rename…" done={(n) => rename(pick[0], n)} />{/if}
{#if fm.list}<Viewer bind:at={viewing} dir={fm.list.path} list={entries} {download} />{/if}
{#if fm.list && pick.length}<MoveDialog bind:open={moving} from={fm.list} things={pick} done={(to) => move(pick, to)} />{/if}

<style>
  .drop { border-radius: var(--radius-lg); min-width: 0; }
  .over { outline: 2px dashed var(--accent); outline-offset: 3px; }
  .way { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 7px; font-size: 0.9rem; color: var(--text-faint); min-width: 0; }
  .way a { color: var(--text-muted); text-decoration: none; overflow-wrap: anywhere; }
  .way a:hover { color: var(--text); }
  .way a[aria-current] { color: var(--text); font-weight: 600; }
  .find { position: relative; flex: 1 1 200px; }
  .find :global(svg) { position: absolute; left: 11px; top: 12px; color: var(--text-faint); }
  .find input { padding-left: 33px; }
  .picked { margin-left: 6px; }
  .loading { opacity: 0.6; }
</style>
