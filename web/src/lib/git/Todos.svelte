<script lang="ts">
  // A repository's to-do list: lines of what is left, ticked when done.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { Trash2, Pencil } from '../icons';
  import { addTodo, deleteTodo, listTodos, setTodo, type Todo } from './api';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo } from '../time.svelte';
  import Linked from './Linked.svelte';
  import type { LinkRule } from './links';

  let { repo, mayChange, rules = [] }: { repo: string; mayChange: boolean; rules?: LinkRule[] } = $props();
  let list = $state<Todo[] | null>(null);
  let error = $state('');
  let text = $state('');
  let editing = $state(0);
  let words = $state('');
  $effect(() => { listTodos(repo).then((l) => ((list = l), (error = '')), (e: Error) => (error = e.message)); });

  const left = $derived(list?.filter((t) => !t.done) ?? []);
  const done = $derived(list?.filter((t) => t.done) ?? []);
  const fail = (e: unknown) => toast(String((e as Error)?.message ?? e), 'warn');
  const send = (p: () => Promise<Todo[]>) => {
    if (!mode.live) return toast('Demo: nothing changed', 'info');
    p().then((l) => (list = l), fail);
  };
  function add() {
    const t = text.trim();
    if (!t) return;
    text = '';
    send(() => addTodo(repo, t));
  }
  function rename(t: Todo) {
    const w = words.trim();
    editing = 0;
    if (w && w !== t.text) send(() => setTodo(repo, t.id, { text: w }));
  }
  function remove(t: Todo) {
    ask({
      title: 'Delete this to-do?',
      body: `“${t.text}” is removed from the list of ${repo}. It can't be brought back.`,
      command: `delete_todo repo=${repo} id=${t.id}`,
      confirmLabel: 'Delete',
      changelog: `Deleted a to-do of ${repo}`,
      run: () => send(() => deleteTodo(repo, t.id)),
    });
  }
  function clear() {
    ask({
      title: `Clear ${done.length} done ${done.length === 1 ? 'to-do' : 'to-dos'}?`,
      body: `Every ticked line is removed from the list of ${repo}. They can't be brought back.`,
      command: `clear_done_todos repo=${repo}`,
      confirmLabel: 'Clear',
      changelog: `Cleared the done to-dos of ${repo}`,
      run: () => send(() => deleteTodo(repo, 'done')),
    });
  }
</script>

<Card title="To do" subtitle="What is left to do in this repository." info="The list is kept in the repository's folder on the server, so it follows a rename and is in every backup. It isn't part of the code: a clone doesn't have it.">
  {#if error}
    <p class="c-warn">{error}</p>
  {:else if list}
    {#if mayChange}
      <form class="c-row add" onsubmit={(e) => { e.preventDefault(); add(); }}>
        <input class="c-input" bind:value={text} maxlength="500" placeholder="Something to do" aria-label="A new to-do" autocomplete="off" />
        <Button type="submit" variant="primary" disabled={!text.trim()}>Add</Button>
      </form>
    {/if}
    {#if list.length === 0}
      <p class="muted">Nothing on the list.</p>
    {/if}
    {#snippet row(t: Todo)}
      <li class:done={t.done}>
        <input type="checkbox" checked={t.done} disabled={!mayChange} aria-label={t.done ? `Not done: ${t.text}` : `Done: ${t.text}`} onchange={() => send(() => setTodo(repo, t.id, { done: !t.done }))} />
        {#if editing === t.id}
          <form class="c-row edit" onsubmit={(e) => { e.preventDefault(); rename(t); }}>
            <!-- svelte-ignore a11y_autofocus -->
            <input class="c-input" bind:value={words} maxlength="500" aria-label="The to-do's words" autofocus onkeydown={(e) => { if (e.key === 'Escape') editing = 0; }} />
            <Button type="submit" size="sm" disabled={!words.trim()}>Save</Button>
            <Button type="button" size="sm" onclick={() => (editing = 0)}>Cancel</Button>
          </form>
        {:else}
          <span class="c-wrap words"><Linked text={t.text} {repo} {rules} /></span>
          <time class="muted c-small" datetime={t.closed ?? t.created}>{t.done ? 'done ' : ''}{fmtAgo(new Date(t.closed ?? t.created))}</time>
          {#if mayChange}
            {#if !t.done}<Button size="sm" variant="ghost" label="Edit" aria-label="Edit “{t.text}”" onclick={() => { editing = t.id; words = t.text; }}>{#snippet icon()}<Pencil />{/snippet}</Button>{/if}
            <Button size="sm" variant="danger" label="Delete…" aria-label="Delete “{t.text}”" onclick={() => remove(t)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
          {/if}
        {/if}
      </li>
    {/snippet}
    {#if left.length}<ul>{#each left as t (t.id)}{@render row(t)}{/each}</ul>{/if}
    {#if done.length}
      <div class="c-row head">
        <h4>Done, {done.length}</h4>
        {#if mayChange}<Button size="sm" onclick={clear}>Clear done…</Button>{/if}
      </div>
      <ul>{#each done as t (t.id)}{@render row(t)}{/each}</ul>
    {/if}
  {/if}
</Card>

<style>
  .add { margin-bottom: 14px; }
  .add input, .edit input { flex: 1; min-width: 0; }
  .edit { flex: 1; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; align-items: center; gap: 10px; padding: 8px 0; border-top: 1px solid var(--line); min-height: 44px; }
  li:first-child { border-top: 0; }
  .words { flex: 1; min-width: 0; }
  .done .words { text-decoration: line-through; color: var(--muted); }
  .head { justify-content: space-between; margin-top: 16px; }
  h4 { margin: 0; font-size: 0.9rem; color: var(--muted); }
</style>
