<script lang="ts">
  // A new tag: its name, what it is made at, and a message if it gets one.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import type { Repo } from './api';
  import { confirmGit } from './actions';
  import { nextTag, validRefName } from './tagName';
  import { reload } from './state.svelte';

  let { open = $bindable(false), repo }: { open?: boolean; repo: Repo } = $props();
  let tag = $state('');
  let ref = $state('');
  let message = $state('');
  $effect(() => {
    if (open) { tag = ''; message = ''; ref = repo.defaultBranch; }
  });
  const taken = $derived(repo.tags.some((t) => t.name === tag));
  const bad = $derived(tag !== '' && !validRefName(tag));

  function submit(e: SubmitEvent) {
    e.preventDefault();
    open = false;
    confirmGit({ action: 'git_tag_create', args: { name: repo.name, tag, ref: ref.trim(), message: message.trim() } }, reload);
  }
</script>

<Dialog bind:open label="New tag">
  <form class="c-stack" onsubmit={submit}>
    <h2>New tag</h2>
    <label class="c-field">Name<input class="c-input mono" bind:value={tag} placeholder={nextTag(repo.tags.map((t) => t.name)) || 'v1.0.0'} autocomplete="off" spellcheck="false" />
      {#if taken}<span class="c-warn">{tag} is already there. A tag isn't moved.</span>{:else if bad}<span class="c-warn">Git doesn't allow that name. Leave out spaces and characters such as ~ ^ : ? * [.</span>{/if}
    </label>
    <label class="c-field">At<input class="c-input mono" bind:value={ref} list="tag-at" autocomplete="off" spellcheck="false" /><small>A branch, a tag or a commit's ID.</small></label>
    <datalist id="tag-at">{#each repo.branches as b (b.name)}<option value={b.name}></option>{/each}</datalist>
    <label class="c-field">Message (optional)<textarea class="c-input" rows="3" maxlength="2000" bind:value={message}></textarea><small>With one, the tag also says who made it and when.</small></label>
    <div class="end"><Button type="button" onclick={() => (open = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!tag || bad || taken || !ref.trim()}>Make it…</Button></div>
  </form>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  textarea { resize: vertical; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
