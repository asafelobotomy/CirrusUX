<script lang="ts">
  // Move from GitHub: list an account's repositories, tick the ones to
  // import, and import them one after another (docs/GIT.md).
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import CodeText from './CodeText.svelte';
  import { listGitHub, type GitHubRepo } from './api';
  import { reload } from './state.svelte';
  import { sendAction } from '../state/actions';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtBytes } from '../format';

  let { open = $bindable(false) }: { open: boolean } = $props();
  let owner = $state('');
  let list = $state<GitHubRepo[] | null>(null);
  let more = $state(false);
  let token = $state(false);
  let error = $state('');
  let busy = $state(false);
  let picked = $state<Record<string, boolean>>({});
  let copy = $state(false);
  // While importing: how each one went.
  let done = $state<Record<string, 'ok' | 'failed' | 'now'>>({});
  let running = $state(false);

  function load() {
    busy = true;
    listGitHub(owner.trim()).then((r) => {
      list = r.repos; more = r.more; token = r.token; error = ''; done = {};
      picked = Object.fromEntries(r.repos.filter((x) => !x.here && !x.odd && !x.fork && !x.archived).map((x) => [x.url, true]));
    }, (e: Error) => { error = e.message; list = null; }).finally(() => (busy = false));
  }
  const can = (r: GitHubRepo) => !r.here && !r.odd && done[r.url] !== 'ok';
  const chosen = $derived((list ?? []).filter((r) => picked[r.url] && can(r)));
  const setAll = (on: boolean) => { picked = Object.fromEntries((list ?? []).filter(can).map((r) => [r.url, on])); };

  function start() {
    const todo = chosen;
    ask({
      title: `Import ${todo.length} from GitHub?`,
      body: `Each is copied here once, with all its branches and tags. Nothing on GitHub changes.${copy ? ' Each also gets its GitHub address as the place it is copied to.' : ''} Issues, pull requests and releases there aren't brought.`,
      command: `git_import_github × ${todo.length}${copy ? ' copy=on' : ''}`,
      confirmLabel: 'Import',
      changelog: `Imported ${todo.length} repositories from GitHub`,
      undo: 'Delete the ones you don\'t want',
      run: async () => {
        if (!mode.live) return toast('Imported (demo: nothing changed)', 'info');
        running = true;
        for (const r of todo) {
          done[r.url] = 'now';
          const cmd = await sendAction({ action: 'git_import_github', args: { name: r.name, url: r.url, ...(copy ? { copy: 'on' } : {}) } }, `Imported ${r.url} as repository ${r.name}`, false, { where: 'the gateway', waitMs: 31 * 60_000 });
          done[r.url] = cmd?.state === 'done' ? 'ok' : 'failed';
        }
        running = false;
        reload();
      },
    });
  }
</script>

<Dialog bind:open label="Import from GitHub" wide>
  <div class="c-stack">
    <h2>Import from GitHub</h2>
    <form class="c-row" onsubmit={(e) => { e.preventDefault(); load(); }}>
      <label class="c-field grow">GitHub account<input class="c-input" bind:value={owner} placeholder="Leave empty for your own, if a GitHub token is set" autocomplete="off" spellcheck="false" /></label>
      <Button type="submit" variant={list ? 'secondary' : 'primary'} disabled={busy || running}>{busy ? 'Loading…' : 'List'}</Button>
    </form>
    {#if error}<p class="c-warn"><CodeText text={error} /></p>{/if}
    {#if list}
      {#if !token}<p class="muted c-small">Only public repositories are listed. For private ones, set a GitHub token under Copy elsewhere in any repository's Settings.</p>{/if}
      {#if list.length === 0}
        <p class="muted">No repositories there.</p>
      {:else}
        <div class="c-row"><Button size="sm" onclick={() => setAll(true)} disabled={running}>Select all</Button><Button size="sm" variant="ghost" onclick={() => setAll(false)} disabled={running}>Select none</Button><span class="muted c-small">{chosen.length} of {list.length} selected</span></div>
        <ul>
          {#each list as r (r.url)}
            <li>
              <label><input type="checkbox" checked={!!picked[r.url] && can(r)} onchange={(e) => (picked[r.url] = e.currentTarget.checked)} disabled={!can(r) || running} />
                <span class="name">{r.name}</span>
                {#if r.private}<span class="c-badge">Private</span>{/if}{#if r.fork}<span class="c-badge">Fork</span>{/if}{#if r.archived}<span class="c-badge">Archived</span>{/if}
                <span class="muted c-small desc">{r.here ? 'Already here' : r.odd ? "Its name can't be used here. Import it by address, under another name." : (r.description ?? '')}</span>
              </label>
              <span class="muted c-small">{done[r.url] === 'ok' ? 'Imported' : done[r.url] === 'failed' ? 'Failed: see Activity' : done[r.url] === 'now' ? 'Importing…' : fmtBytes(r.kb * 1024, false, true)}</span>
            </li>
          {/each}
        </ul>
        {#if more}<p class="muted c-small">Only the first 500 are listed.</p>{/if}
        <label class="check"><input type="checkbox" bind:checked={copy} disabled={running} />Keep copying each to GitHub<span class="muted c-small">Sets its GitHub address under Copy elsewhere, with the default rule.</span></label>
      {/if}
    {/if}
    <div class="end">
      <Button onclick={() => (open = false)}>{Object.keys(done).length ? 'Close' : 'Cancel'}</Button>
      {#if list?.length}<Button variant="primary" onclick={start} disabled={chosen.length === 0 || running}>{running ? 'Importing…' : `Import ${chosen.length}…`}</Button>{/if}
    </div>
  </div>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  .grow { flex: 1; min-width: 0; }
  .c-row { align-items: flex-end; }
  ul { list-style: none; margin: 0; padding: 0; max-height: 46vh; overflow-y: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); }
  li { display: flex; gap: 12px; align-items: center; justify-content: space-between; padding: 7px 12px; }
  li + li { border-top: 1px solid var(--border); }
  li label { display: flex; gap: 8px; align-items: center; min-width: 0; flex: 1; }
  .name { font-family: var(--font-mono); font-size: 0.9rem; }
  .desc { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .check { display: grid; grid-template-columns: auto 1fr; gap: 2px 10px; align-items: center; }
  .check span { grid-column: 2; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
