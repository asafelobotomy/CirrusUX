<script lang="ts">
  // One AUR package of a release: what the check found and what would
  // change on the AUR, and from there the submission. Opening it is what
  // asks the AUR and downloads the package's sources.
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import CodeText from './CodeText.svelte';
  import FileDiffs from './FileDiffs.svelte';
  import { confirmGit } from './actions';
  import { aurPage, lookAur, type AurView } from './aur';
  import type { Release } from './releases';
  import { reload } from './state.svelte';

  let { open = $bindable(false), repo, release, name }: { open?: boolean; repo: string; release: Release | null; name: string } = $props();
  let view = $state.raw<AurView | null>(null);
  let error = $state('');
  let turn = 0;

  function look() {
    if (!release) return;
    const mine = ++turn;
    view = null;
    error = '';
    lookAur(repo, release.id, name).then((v) => mine === turn && (view = v), (e: Error) => mine === turn && (error = e.message));
  }
  $effect(() => {
    if (open) look();
    else turn++;
  });
  const ready = $derived(!!view && view.key && !view.same && !view.problems.length);

  function submit() {
    if (!view || !release) return;
    open = false;
    confirmGit({ action: 'git_aur_submit', args: { name: repo, id: release.id, tag: release.tag, package: name, base: view.base } }, reload);
  }
</script>

<Dialog bind:open wide label="Submit {name} to the AUR">
  <div class="c-stack">
    <h2>Submit {name}</h2>
    {#if error}
      <p class="c-warn"><CodeText text={error} /></p>
    {:else if !view}
      <p class="muted" role="status">Checking… Downloads each source to compare its checksum, so this can take minutes.</p>
    {:else}
      <p>{#if view.now}<a href={aurPage(name)} target="_blank" rel="noreferrer noopener">AUR</a>: <code>{view.now}</code>{' · '}This release: <code>{view.version}</code>{:else}<Badge tone="warn">New package</Badge> The AUR has no {name} yet. This makes it, with you as its maintainer.{/if}</p>
      {#if view.same}<p>The AUR has these files already.</p>
      {:else if view.problems.length}
        <div class="c-warn"><strong>Not ready to submit</strong><ul>{#each view.problems as p (p)}<li>{p}</li>{/each}</ul></div>
      {:else}<p><Badge tone="ok">Checks passed</Badge> Read the changes below: nothing here runs the PKGBUILD.</p>{/if}
      {#if view.notes.length}<ul class="muted c-small">{#each view.notes as n (n)}<li>{n}</li>{/each}</ul>{/if}
      {#if !view.key}<p class="c-warn">This server has no AUR key yet. Create one under AUR key on the <a href="#/git">Repositories page</a>.</p>{/if}
      {#if !view.same}
        <p class="muted c-small">Everyone will see the commit as by {view.by}, from your Git profile.</p>
        <FileDiffs files={view.files} truncated={view.truncated} what="This change" />
      {/if}
    {/if}
    <div class="c-end">
      <Button onclick={() => (open = false)}>Close</Button>
      {#if error || (view && !view.same)}<Button onclick={look}>Check again</Button>{/if}
      {#if view && !view.same}<Button variant="primary" disabled={!ready} onclick={submit}>Submit…</Button>{/if}
    </div>
  </div>
</Dialog>

<style>
  h2 { font-size: 1.134rem; font-weight: 600; overflow-wrap: anywhere; }
  ul { margin: 6px 0 0; padding-left: 20px; }
  li { overflow-wrap: anywhere; }
</style>
