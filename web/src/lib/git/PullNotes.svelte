<script lang="ts">
  // Notes on a pull request: what was tried, what is left. Oldest first,
  // with a box to add one.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { Trash2 } from '../icons';
  import CodeText from './CodeText.svelte';
  import Markdown from './Markdown.svelte';
  import { addNote, deleteNote } from './api';
  import { gitHref } from './diff';
  import { noteProblem, type PullDetail } from './pulls';
  import { mode } from '../api.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { fmtAgo, fmtDayTime } from '../time.svelte';

  let { repo, pull, mayChange, onchanged }: { repo: string; pull: PullDetail; mayChange: boolean; onchanged: (p: PullDetail) => void } = $props();
  let body = $state('');
  let busy = $state(false);
  let failed = $state('');
  const problem = $derived(noteProblem(body));
  const href = (path: string) => gitHref({ repo, tab: 'files', ref: pull.base, path });

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (!body.trim() || problem || busy) return;
    if (!mode.live) return toast('Added (demo: nothing changed)', 'info');
    busy = true;
    try {
      onchanged(await addNote(repo, pull.number, body));
      [body, failed] = ['', ''];
    } catch (err) {
      failed = (err as Error).message;
    } finally {
      busy = false;
    }
  }

  function remove(id: number) {
    ask({
      title: 'Delete this note?',
      body: 'This can\'t be undone.',
      command: `delete_note repo=${repo} number=${pull.number} note=${id}`,
      confirmLabel: 'Delete', danger: true,
      changelog: `Deleted a note from pull request ${pull.number} of ${repo}`,
      run: () => {
        if (!mode.live) return toast('Deleted (demo: nothing changed)', 'info');
        deleteNote(repo, pull.number, id).then(onchanged, (e: Error) => toast(e.message, 'warn'));
      },
    });
  }
</script>

<Card title="Notes">
  <div class="c-stack">
    {#each pull.notes ?? [] as n (n.id)}
      <article>
        <div class="c-between">
          <span class="muted c-small" title={fmtDayTime(new Date(n.at))}>{n.who || 'Someone'} · {fmtAgo(new Date(n.at))}</span>
          {#if mayChange}<Button size="sm" variant="danger" label="Delete…" aria-label="Delete the note from {fmtDayTime(new Date(n.at))}" onclick={() => remove(n.id)}>{#snippet icon()}<Trash2 />{/snippet}</Button>{/if}
        </div>
        <Markdown text={n.body} {href} />
      </article>
    {:else}
      <p class="muted">No notes yet.{mayChange ? ' Note what you tried or what is left.' : ''}</p>
    {/each}
    {#if mayChange}
      <form onsubmit={add} class="c-tight">
        <label class="c-field">Add a note
          <textarea class="c-input" rows="3" bind:value={body} placeholder="Markdown works"></textarea>
        </label>
        {#if failed}<p class="c-warn"><CodeText text={failed} /></p>{:else if problem}<p class="c-warn c-small">{problem}</p>{/if}
        <div><Button type="submit" disabled={!body.trim() || !!problem || busy}>Add</Button></div>
      </form>
    {/if}
  </div>
</Card>

<style>
  article { border-bottom: 1px solid var(--border); padding-bottom: 12px; }
</style>
