<script lang="ts">
  // Where new apps keep things, set once: a folder for each kind of media,
  // and the disk for apps' data and cache. Installed apps aren't touched.
  import { onMount } from 'svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import { Check, Pencil, TriangleAlert } from '../icons';
  import { can, mode } from '../api.svelte';
  import { fmtBytes } from '../format';
  import { defaults, loadDefaults, saveDefaults } from '../state/appDefaults.svelte';
  import { store } from '../state/store.svelte';
  import { toast } from '../state/ui.svelte';

  onMount(() => void loadDefaults());

  let editing = $state(false);
  let busy = $state(false);
  let error = $state('');
  let folders = $state<Record<string, string>>({});
  let data = $state('');
  let cache = $state('');

  const d = $derived(defaults.now);
  const roots = $derived(store.host?.mediaRoots ?? []);
  const known = $derived((store.storage?.roots ?? []).filter((r) => roots.includes(r.path)).flatMap((r) => [r.path, ...r.children.filter((c) => /^[A-Za-z0-9._@+-]+$/.test(c.name)).map((c) => `${r.path}/${c.name}`)]));
  const room = (path: string) => {
    const p = d?.places.find((x) => x.path === path);
    return !p ? '' : p.problem ? p.problem : `${fmtBytes(p.free)} free${p.backedUp ? '' : ', not in the nightly backup'}`;
  };

  function edit(): void {
    if (!d) return;
    // Suggestions stay suggestions: only what the owner chose is filled in.
    folders = Object.fromEntries(d.folders.map((f) => [f.key, f.set ? f.folder : '']));
    data = d.data;
    cache = d.cache;
    error = '';
    editing = true;
  }

  async function save(e: Event): Promise<void> {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await saveDefaults(Object.fromEntries(Object.entries(folders).map(([k, v]) => [k, v.trim().replace(/(.)\/+$/, '$1')])), data, cache);
      editing = false;
      toast('Saved. New apps start with these.');
    } catch (x) {
      error = (x as Error).message;
    }
    busy = false;
  }
</script>

<Card title="Storage for new apps" subtitle="Each install starts with these. You can still change them there." info="Apps already installed keep the folders they have. A media folder that doesn't exist yet is made when an app first needs it.">
  {#snippet actions()}{#if d && !editing && can('apps', 'all')}<Button size="sm" variant="ghost" label="Edit" onclick={edit}>{#snippet icon()}<Pencil />{/snippet}</Button>{/if}{/snippet}
  {#if !d}
    <p class="muted">{defaults.error || 'Loading…'}</p>
  {:else if editing}
    <form onsubmit={save}>
      <div class="c-grid" style:--min="240px">
        {#each d.folders as f (f.key)}
          <label class="c-field">{f.label}<input class="c-input mono" bind:value={folders[f.key]} placeholder={f.folder} list="media-folders" spellcheck="false" autocapitalize="off" /></label>
        {/each}
      </div>
      <datalist id="media-folders">{#each known as k}<option value={k}></option>{/each}</datalist>
      <p class="c-small faint">Inside {roots.join(' or ')}. Left empty, the one shown is used.</p>
      {#if d.places.length > 1}
        <div class="c-grid" style:--min="240px">
          <label class="c-field">Apps' data<select class="c-input mono" bind:value={data}>{#each d.places as p}<option value={p.path} disabled={!!p.problem}>{p.path}</option>{/each}</select><small>{room(data)}</small></label>
          <label class="c-field">Apps' cache<select class="c-input mono" bind:value={cache}>{#each d.places as p}<option value={p.path} disabled={!!p.problem}>{p.path}</option>{/each}</select><small>{room(cache)}</small></label>
        </div>
      {/if}
      {#if error}<p class="c-note c-bad" role="alert"><TriangleAlert />{error}</p>{/if}
      <div class="c-row"><Button variant="primary" type="submit" disabled={busy}>{#snippet icon()}<Check />{/snippet}{busy ? 'Saving…' : 'Save'}</Button><Button onclick={() => (editing = false)}>Cancel</Button></div>
    </form>
  {:else}
    <dl class="c-facts">
      {#each d.folders as f (f.key)}<div><dt>{f.label}</dt><dd class="mono">{f.folder}</dd></div>{/each}
      <div><dt>Apps' settings</dt><dd class="mono">{store.host?.appsDir}</dd></div>
      <div><dt>Apps' data</dt><dd><span class="mono">{d.data}</span>{#if room(d.data)}<br /><span class="c-small faint">{room(d.data)}</span>{/if}</dd></div>
      <div><dt>Apps' cache</dt><dd><span class="mono">{d.cache}</span>{#if room(d.cache)}<br /><span class="c-small faint">{room(d.cache)}</span>{/if}</dd></div>
    </dl>
    {#if d.places.length < 2 && can('apps', 'all')}<p class="c-small faint">To offer another disk for data and cache, set <code>APPS_PLACES</code> on {mode.server} (docs/CONFIG.md).</p>{/if}
    {#if store.host?.uid !== undefined}<p class="c-small faint">Apps use media folders as user {store.host.uid}, group {store.host.gid}. Their time zone is {store.host.tz}.</p>{/if}
  {/if}
</Card>

<style>
  form { display: flex; flex-direction: column; gap: 16px; }
</style>
