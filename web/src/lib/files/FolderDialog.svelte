<script lang="ts">
  // Picks the folder to copy or move things to, on any drive that may be
  // changed.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { fmtBytes } from '../format';
  import { ChevronRight, Folder, HardDrive } from '../icons';
  import { listFolder } from './api';
  import { dirOf, join, trail, within, type Drive, type Listing } from './files';
  import type { Thing } from './moves.svelte';
  let { way = $bindable(''), from, things, drives, done }: { way?: 'copy' | 'move' | ''; from: string; things: Thing[]; drives: Drive[]; done: (to: string, move: boolean) => void } = $props();
  let at = $state<Listing | null>(null);
  let error = $state('');
  let loading = $state(false);
  let asked = 0;
  async function show(path: string): Promise<void> {
    const n = ++asked;
    loading = true;
    try {
      const l = await listFolder(path);
      if (n !== asked) return;
      at = l;
      error = '';
    } catch (e) {
      if (n === asked) error = (e as Error).message;
    }
    if (n === asked) loading = false;
  }
  $effect(() => { if (way) { at = null; error = ''; void show(from); } });
  const does = $derived(way === 'move' ? 'Move' : 'Copy');
  const open = $derived(drives.filter((d) => !d.locked));
  const folders = $derived(at?.entries.filter((e) => e.type === 'folder' && !e.locked && !things.some((t) => t.folder && t.path === join(at!.path, e.name))) ?? []);
  const no = $derived(!at ? 'Pick a folder first' : at.locked ? at.locked : at.readOnly ? 'This folder is view only' : way === 'move' && things.every((t) => dirOf(t.path) === at!.path) ? 'It is in this folder already' : things.some((t) => t.folder && within(at!.path, t.path)) ? "A folder can't be put inside itself" : '');
</script>

<Dialog bind:open={() => !!way, (v) => { if (!v) way = ''; }} label="{does} to a folder">
  <div class="c-stack">
    <h2>{does} {things.length === 1 ? things[0].path.slice(things[0].path.lastIndexOf('/') + 1) : `${things.length} things`} to…</h2>
    {#if open.length > 1}
      <div class="drives" role="group" aria-label="Drives">
        {#each open as d (d.path)}<button aria-pressed={at?.place === d.path} onclick={() => show(d.path)}><HardDrive size={14} />{d.label}{#if d.diskSize}<small>{fmtBytes(d.diskFree)} free</small>{/if}</button>{/each}
      </div>
    {/if}
    {#if at}
      <nav class="way mono" aria-label="Where to">{#each trail(at.label, at.place, at.path) as t, i}{#if i}<ChevronRight size={13} />{/if}<button onclick={() => show(t.path)} aria-current={t.path === at.path ? 'location' : undefined}>{t.label}</button>{/each}</nav>
      <ul class:loading>
        {#each folders as f (f.name)}<li><button onclick={() => show(join(at!.path, f.name))}><Folder size={16} /><span class="c-grow">{f.name}</span><ChevronRight size={14} /></button></li>
        {:else}<li class="muted none">No folders here.</li>{/each}
      </ul>
    {:else if !error}<p class="muted">Loading…</p>{/if}
    {#if error}<p class="c-warn c-small" role="alert">{error}</p>{/if}
    {#if way === 'move'}<p class="c-small muted">On another disk, the original is deleted once everything is copied, and there is no Undo.</p>{/if}
    <div class="c-end end"><Button onclick={() => (way = '')}>Cancel</Button><Button variant="primary" disabled={!!no || loading} title={no || undefined} onclick={() => { const move = way === 'move'; way = ''; done(at!.path, move); }}>{does} here</Button></div>
  </div>
</Dialog>

<style>
  .drives { display: flex; flex-wrap: wrap; gap: 8px; }
  .drives button { display: flex; align-items: center; gap: 7px; padding: 7px 11px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface-2); color: var(--text); font: inherit; font-size: 0.867rem; }
  .drives button[aria-pressed='true'] { border-color: var(--accent); background: var(--accent-soft); }
  .drives small { color: var(--text-muted); }
  .way { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 0.867rem; color: var(--text-faint); }
  .way button { padding: 2px 0; border: 0; background: none; color: var(--text-muted); font: inherit; }
  .way button[aria-current] { color: var(--text); font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 4px; border: 1px solid var(--border); border-radius: 12px; background: var(--bg); height: 260px; overflow: auto; }
  .loading { opacity: 0.6; }
  li button { display: flex; align-items: center; gap: 10px; width: 100%; padding: 9px 10px; border: 0; border-radius: 8px; background: none; color: var(--text); font: inherit; text-align: left; overflow-wrap: anywhere; }
  li button:hover { background: var(--hover); }
  li :global(svg) { flex: none; color: var(--text-muted); }
  .none { padding: 12px; font-size: 0.9rem; }
  .end { justify-content: flex-end; }
</style>
