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
  import Uploads from '../lib/files/Uploads.svelte';
  import { panelTransfers, serverTransfers } from '../lib/files/api';
  import { fromSub, toSub, trail } from '../lib/files/files';
  import { merged, type Transfer } from '../lib/files/transfers';
  import { download, fixed, fm, loadPlaces, makeFolder, move, openFolder, permit, picked, reload, remove, rename, send } from '../lib/files/manager.svelte';
  import { fmtBytes } from '../lib/format';
  import { has, mode } from '../lib/api.svelte';
  import { power } from '../lib/state/power.svelte';
  import { go, toast, ui } from '../lib/state/ui.svelte';
  import { ArrowLeftRight, ChevronRight, Download, FolderPlus, History, Lock, Pencil, Plus, RefreshCw, RotateCcw, Search, Trash2, Upload } from '../lib/icons';

  const on = $derived(has('files'));
  const awake = $derived(!mode.live || power.state === 'awake');
  const deletedOpen = $derived(ui.sub === '~deleted');
  const path = $derived(deletedOpen ? '' : fromSub(ui.sub) || (fm.places?.drives[0]?.path ?? ''));
  const pick = $derived(picked());
  const why = $derived(fixed());
  const names = $derived(fm.list?.entries.map((e) => e.name) ?? []);
  const sum = (l: { size: number }[]) => fmtBytes(l.reduce((n, e) => n + e.size, 0), true, true);
  const drive = $derived(fm.places?.drives.filter((d) => path === d.path || path.startsWith(d.path + '/')).sort((a, b) => b.path.length - a.path.length)[0]);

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
    void openFolder(path);
  });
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
    if (files.length < items.length) toast('Folders are left out. Make the folder here, then drop its files in.', 'warn');
    void send(files);
  }
</script>

<div class="c-page">
  <PageHead title="File manager" lede={mode.may.files === 'own' ? `The folders on ${mode.server} you may use.` : `Browse, move and tidy the files on every drive ${mode.server} has.`} />

  {#if !on}
    <Card title="Not switched on yet" subtitle="It can read and change files as root, so it is off until you switch it on.">
      {#snippet actions()}<Button size="sm" onclick={() => go('settings')}>Open Settings</Button>{/snippet}
      <p class="muted">Run setup from Settings and choose File transfer and File manager under Pages and apps. If setup can't switch it on, allow that for 7 days first, on {mode.server}:</p>
      <CodeLine text="sudo cirrusux-setup panel-setup" label="Copy" wrap />
      <p class="muted">docs/FILES.md says which folders it opens, and how to let it only look.</p>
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
              <Button size="sm" variant="ghost" aria-label="Look again" title="Look again" onclick={() => void reload()}>{#snippet icon()}<RefreshCw />{/snippet}</Button>
              {#if pick.length}
                <span class="c-small picked"><b>{pick.length} picked</b>{pick.some((e) => e.type === 'folder') ? '' : ` · ${sum(pick)}`}</span>
                {#if pick.length === 1 && pick[0].type === 'file'}<Button size="sm" onclick={() => download(pick[0])}>{#snippet icon()}<Download />{/snippet}Download</Button>{/if}
                {#if !why}
                  <Button size="sm" disabled={fm.busy} onclick={() => (moving = true)}>{#snippet icon()}<ArrowLeftRight />{/snippet}Move…</Button>
                  {#if pick.length === 1}<Button size="sm" disabled={fm.busy} onclick={() => (renaming = true)}>{#snippet icon()}<Pencil />{/snippet}Rename…</Button>{/if}
                  <Button size="sm" variant="danger" disabled={fm.busy} onclick={() => remove(pick)}>{#snippet icon()}<Trash2 />{/snippet}Delete…</Button>
                {/if}
              {/if}
            </div>
            <input bind:this={input} type="file" multiple hidden onchange={() => { void send([...(input.files ?? [])]); input.value = ''; }} />
            {#if fm.error}<p class="c-warn" role="alert">{fm.error}</p>
            {:else if fm.list}
              {#if fm.list.entries.length}<div class:loading={fm.loading}><FileTable {path} entries={fm.list.entries} bind:picked={fm.picked} {grid} /></div>
              {:else}<div class="c-empty"><FolderPlus size={22} /><p>{fm.match ? `Nothing here has “${fm.match}” in its name.` : 'This folder is empty.'}</p></div>{/if}
              <p class="c-small faint">{fm.list.total === 1 ? '1 item' : `${fm.list.total} items`} · {sum(fm.list.entries)} in files{fm.list.total > fm.list.entries.length ? `. The first ${fm.list.entries.length} are shown: search to find the others` : ''}{why ? '' : ' · drop files anywhere here to upload'}</p>
            {:else}<p class="muted">Looking…</p>{/if}
          </Card>
        </div>
        {#if fm.list && !fm.error}<FilePanel list={fm.list} picked={pick} {why} busy={fm.busy} {history} {permit} />{/if}
      </div>
    {/if}
    <div class="c-grid" style:--min="240px">
      <p class="c-note"><RotateCcw />Deleting moves things to Deleted files first. They stay there until you empty it.</p>
      <p class="c-note"><History />Moving, renaming, deleting and permission changes are confirmed, written to Activity, and can be undone.</p>
      <p class="c-note"><Lock />App folders and system files are shown but locked. Change those from the app's own page.</p>
    </div>
  {:else if fm.error}<Card tone="warn" title="The drives didn't load"><p class="muted">{fm.error}</p><div><Button onclick={() => void loadPlaces()}>Try again</Button></div></Card>
  {:else}<p class="muted">Looking…</p>{/if}
</div>

<NameDialog bind:open={newFolder} title="New folder" taken={names} label="Make it" done={makeFolder} />
{#if pick.length === 1}<NameDialog bind:open={renaming} title="Rename {pick[0].name}" start={pick[0].name} taken={names} label="Rename…" done={(n) => rename(pick[0], n)} />{/if}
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
