<script lang="ts">
  // Changing a pull request's title, description, and where it goes.
  import CodeText from './CodeText.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { changePull, type Repo } from './api';
  import { MAX_TITLE, openProblem, type PullDetail } from './pulls';
  import { mode } from '../api.svelte';
  import { toast } from '../state/ui.svelte';

  let { open = $bindable(), repo, pull, onsaved }: { open: boolean; repo: Repo; pull: PullDetail; onsaved: (p: PullDetail) => void } = $props();
  let title = $state('');
  let body = $state('');
  let base = $state('');
  let busy = $state(false);
  let failed = $state('');
  $effect(() => {
    if (open) [title, body, base, failed] = [pull.title, pull.body, pull.base, ''];
  });
  const problem = $derived(openProblem(title, body, base, pull.head));

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (problem || busy) return;
    if (!mode.live) {
      open = false;
      return toast('Saved (demo: nothing changed)', 'info');
    }
    busy = true;
    try {
      onsaved(await changePull(repo.name, pull.number, { title, body, ...(base !== pull.base ? { base } : {}) }));
      open = false;
    } catch (err) {
      failed = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog bind:open label="Edit pull request {pull.number}" wide>
  <form onsubmit={submit} class="c-stack">
    <h2>Edit pull request #{pull.number}</h2>
    <label class="c-field">Title
      <input class="c-input" type="text" bind:value={title} maxlength={MAX_TITLE} autocomplete="off" />
    </label>
    <label class="c-field">Description
      <textarea class="c-input" rows="8" bind:value={body}></textarea>
    </label>
    {#if pull.state === 'open'}
      <label class="c-field">Goes into
        <select class="c-input mono" bind:value={base}>
          {#each repo.branches.filter((b) => b.name !== pull.head) as b (b.name)}<option value={b.name}>{b.name}</option>{/each}
          {#if !repo.branches.some((b) => b.name === base)}<option value={base}>{base}</option>{/if}
        </select>
        <small>Changing this changes which commits and changes the pull request shows.</small>
      </label>
    {/if}
    {#if failed}<p class="c-warn"><CodeText text={failed} /></p>{:else if problem}<p class="c-warn c-small">{problem}</p>{/if}
    <div class="end">
      <Button type="button" onclick={() => (open = false)}>Cancel</Button>
      <Button variant="primary" type="submit" disabled={!!problem || busy}>{busy ? 'Saving…' : 'Save'}</Button>
    </div>
  </form>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  textarea { resize: vertical; line-height: 1.5; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
