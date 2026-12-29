<script lang="ts">
  // One card for each place there is to open, and one for what was deleted.
  import Meter from '../components/Meter.svelte';
  import { fmtBytes } from '../format';
  import { FolderOpen, HardDrive, House, Lock, RotateCcw } from '../icons';
  import { toSub, type Places } from './files';
  let { places, open, rail = false }: { places: Places; open: string; /** One below the other, beside the files. */ rail?: boolean } = $props();
  const kept = $derived(places.deleted.reduce((n, d) => n + d.size, 0));
</script>

<nav class="cards" class:rail aria-label="Drives">
  {#each places.drives as d (d.path)}
    {@const Icon = d.path.startsWith('/home/') ? House : d.diskSize ? HardDrive : FolderOpen}
    <a href="#/file-manager/{toSub(d.path)}" aria-current={open === d.path ? 'page' : undefined}>
      <b><Icon size={16} /><span class="c-trim">{d.label}</span>{#if d.locked}<Lock size={12} />{/if}</b>
      <span class="c-trim">{d.diskSize ? `${fmtBytes(d.diskFree)} free of ${fmtBytes(d.diskSize, d.diskSize >= 1e12)}` : d.path}</span>
      {#if d.diskSize}<Meter value={d.diskSize - d.diskFree} max={d.diskSize} tone={d.diskFree / d.diskSize < 0.1 ? 'warn' : 'accent'} label="{d.label}: used" />{/if}
    </a>
  {/each}
  <a href="#/file-manager/~deleted" aria-current={open === '~deleted' ? 'page' : undefined}>
    <b><RotateCcw size={16} />Deleted files</b>
    <span>{places.deleted.length ? `${places.deleted.length} kept · ${places.deleted.some((d) => d.more || (d.type === 'folder' && !d.counted)) ? 'over ' : ''}${fmtBytes(kept, true, true)}` : 'Nothing kept'}</span>
  </a>
</nav>

<style>
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 10px; }
  .rail { grid-template-columns: minmax(0, 1fr); gap: 8px; }
  a { display: flex; flex-direction: column; gap: 7px; min-width: 0; padding: 13px 15px; border: 1px solid var(--border); border-radius: 14px; background: var(--surface); color: var(--text); text-decoration: none; }
  a:hover { border-color: var(--border-strong); }
  a[aria-current] { background: var(--accent-soft); border-color: color-mix(in oklab, var(--accent) 45%, var(--border)); }
  b { display: flex; align-items: center; gap: 8px; font-size: 0.934rem; font-weight: 600; }
  b :global(svg) { flex: none; color: var(--text-muted); }
  a[aria-current] b :global(svg) { color: var(--accent); }
  a > span { font-size: 0.834rem; color: var(--text-muted); }
  .rail a { padding: 11px 13px; }
  @media (max-width: 639px) { .cards { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
