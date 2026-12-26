<script lang="ts">
  // The folders someone may use, each to read or to change.
  import Button from '../components/Button.svelte';
  import { folderProblem, type PersonFolder } from './people';
  import { FolderPlus, X } from '../icons';
  let { folders, change, suggest = [] }: { folders: PersonFolder[]; change: (f: PersonFolder[]) => void; suggest?: string[] } = $props();
  let path = $state('');
  const id = $props.id();
  const problem = $derived(path ? folderProblem(path, folders) : '');

  function add(e: SubmitEvent): void {
    e.preventDefault();
    e.stopPropagation();
    if (!path || problem) return;
    change([...folders, { path, change: false }]);
    path = '';
  }
</script>

<div class="c-tight">
  {#each folders as f (f.path)}
    <div class="one">
      <code class="c-grow c-wrap">{f.path}</code>
      <label><input type="checkbox" checked={f.change} onchange={(e) => change(folders.map((x) => (x.path === f.path ? { ...x, change: e.currentTarget.checked } : x)))} /> May change</label>
      <button type="button" aria-label="Take {f.path} away" title="Take it away" onclick={() => change(folders.filter((x) => x.path !== f.path))}><X size={15} /></button>
    </div>
  {:else}
    <p class="c-note">No folders yet, so there is nothing to see. Add the ones they may use.</p>
  {/each}
  <form class="add" onsubmit={add}>
    <input class="c-input mono" bind:value={path} list="{id}-drives" placeholder="/mnt/media" aria-label="A folder's full path" aria-invalid={!!problem} aria-describedby={problem ? `${id}-p` : undefined} autocomplete="off" spellcheck="false" />
    <datalist id="{id}-drives">{#each suggest as s}<option value={s}></option>{/each}</datalist>
    <Button type="submit" disabled={!path || !!problem}>{#snippet icon()}<FolderPlus />{/snippet}Add a folder</Button>
  </form>
  {#if problem}<p class="c-small c-warn" id="{id}-p">{problem}</p>{/if}
</div>

<style>
  .one { display: flex; align-items: center; gap: 12px; padding: 6px 8px 6px 12px; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); }
  code { font-size: 0.867rem; }
  label { display: inline-flex; align-items: center; gap: 7px; font-size: 0.867rem; color: var(--text-muted); white-space: nowrap; }
  input[type='checkbox'] { accent-color: var(--accent); width: 16px; height: 16px; }
  button { display: inline-flex; padding: 7px; border: 0; border-radius: 8px; background: none; color: var(--text-muted); }
  button:hover { background: var(--hover); color: var(--text); }
  .add { display: flex; gap: 8px; flex-wrap: wrap; }
  .add input { flex: 1 1 180px; width: auto; }
</style>
