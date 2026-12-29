<script lang="ts">
  // New repository or import: the name (checked as the gateway checks it),
  // then a description or the address to import from.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { validRepoName } from './diff';
  import { confirmGit } from './actions';
  import type { ActionReq } from '../state/actions';
  import { gitData, reload } from './state.svelte';
  import { listRepos } from './api';

  let { kind = $bindable(), onmany }: { kind: 'create' | 'import' | null; /** Asked for the import of many from GitHub. */ onmany?: () => void } = $props();

  let open = $state(false);
  let name = $state('');
  let description = $state('');
  let url = $state('');
  $effect(() => {
    open = kind !== null;
  });
  $effect(() => {
    if (!open) kind = null;
  });

  // An import's name defaults to the last part of its address.
  $effect(() => {
    if (kind !== 'import' || name) return;
    const m = /\/([^/]+?)(\.git)?\/?$/.exec(url);
    if (m && validRepoName(m[1].toLowerCase())) name = m[1].toLowerCase();
  });

  // The names in use, so a taken one is said while typing (the gateway refuses it with CG-303).
  let names = $state.raw<string[]>([]);
  $effect(() => {
    void gitData.v;
    if (open) listRepos().then((l) => (names = l.map((r) => r.name)), () => {});
  });
  const taken = $derived(names.includes(name));
  const nameOk = $derived(validRepoName(name) && !taken);
  const urlOk = $derived(/^https:\/\/[^/\s]+\/\S+/.test(url));
  const ready = $derived(nameOk && (kind === 'create' || urlOk) && description.length <= 200);

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!ready) return;
    const req: ActionReq = kind === 'import'
      ? { action: 'git_import', args: { name, url } }
      : { action: 'git_create', args: { name, description } };
    open = false;
    confirmGit(req, reload);
    name = description = url = '';
  }
</script>

<Dialog bind:open label={kind === 'import' ? 'Import repository' : 'New repository'}>
  <form onsubmit={submit} class="c-stack">
    <h2>{kind === 'import' ? 'Import repository' : 'New repository'}</h2>
    {#if kind === 'import'}
      <label class="c-field">
        Address
        <input class="c-input" type="text" bind:value={url} placeholder="https://github.com/you/project.git" autocomplete="off" spellcheck="false" />
        {#if url && !urlOk}<span class="c-warn">Only an https:// address can be imported.</span>{/if}
        <small>Copied once, over https. For a private one, use https://user:token@… The token isn't kept.</small>
      </label>
    {/if}
    <label class="c-field">
      Name
      <input class="c-input" type="text" bind:value={name} placeholder="my-project" autocomplete="off" spellcheck="false" />
      {#if taken}
        <span class="c-warn">A repository called {name} already exists.</span>
      {:else if name && !nameOk}
        <span class="c-warn">Lower-case letters, digits and . - _ Start with a letter or digit, up to 64, not ending in .git.</span>
      {/if}
    </label>
    {#if kind === 'create'}
      <label class="c-field">
        Description (optional)
        <input class="c-input" type="text" bind:value={description} maxlength="200" />
      </label>
    {/if}
    <div class="end">
      {#if kind === 'import' && onmany}<Button type="button" variant="ghost" onclick={() => { open = false; onmany(); }}>Many from GitHub…</Button>{/if}
      <Button type="button" onclick={() => (open = false)}>Cancel</Button>
      <Button variant="primary" type="submit" disabled={!ready}>{kind === 'import' ? 'Bring it in…' : 'Create…'}</Button>
    </div>
  </form>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
