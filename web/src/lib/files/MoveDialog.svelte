<script lang="ts">
  // Picks the folder to move things to, on the same drive.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { ChevronRight, Folder } from '../icons';
  import { listFolder } from './api';
  import { join, trail, within, type Entry, type Listing } from './files';
  let { open = $bindable(false), from, things, done }: { open?: boolean; from: Listing; things: Entry[]; done: (to: string) => void } = $props();
  let at = $state<Listing | null>(null);
  let error = $state('');
  let loading = $state(false);
  async function show(path: string): Promise<void> {
    loading = true;
    try {
      at = await listFolder(path);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
    loading = false;
  }
  $effect(() => { if (open) { at = null; void show(from.path); } });
  const moving = $derived(things.map((t) => join(from.path, t.name)));
  const folders = $derived(at?.entries.filter((e) => e.type === 'folder' && !e.locked && !moving.includes(join(at!.path, e.name))) ?? []);
  const no = $derived(!at || at.path === from.path || at.locked || moving.some((m) => within(at!.path, m)));
</script>

<Dialog bind:open label="Move to a folder">
  <div class="c-stack">
    <h2>Move {things.length === 1 ? things[0].name : `${things.length} things`}</h2>
    {#if at}
      <nav class="way mono" aria-label="Where to">{#each trail(at.label, at.place, at.path) as t, i}{#if i}<ChevronRight size={13} />{/if}<button onclick={() => show(t.path)} aria-current={t.path === at.path ? 'location' : undefined}>{t.label}</button>{/each}</nav>
      <ul class:loading>
        {#each folders as f (f.name)}<li><button onclick={() => show(join(at!.path, f.name))}><Folder size={16} /><span class="c-grow">{f.name}</span><ChevronRight size={14} /></button></li>
        {:else}<li class="muted none">No folders in here.</li>{/each}
      </ul>
    {:else if !error}<p class="muted">Looking…</p>{/if}
    {#if error}<p class="c-warn c-small" role="alert">{error}</p>{/if}
    <p class="c-small muted">Things can move within {from.label}. To another disk, they have to be copied, which the panel doesn't do.</p>
    <div class="c-end end"><Button onclick={() => (open = false)}>Cancel</Button><Button variant="primary" disabled={!!no} onclick={() => { open = false; done(at!.path); }}>Move here…</Button></div>
  </div>
</Dialog>

<style>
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
