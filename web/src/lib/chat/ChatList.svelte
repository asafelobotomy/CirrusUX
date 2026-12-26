<script lang="ts">
  // The person's saved conversations, the latest first.
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Menu from '../components/Menu.svelte';
  import { chats, deleteAllChats, deleteChat, renameChat } from '../state/chat.svelte';
  import { go } from '../state/ui.svelte';
  import { fmtAgo } from '../time.svelte';
  import { Pencil, Plus, Trash2 } from '../icons';

  let { onpick }: { /** A conversation was chosen: the phone closes the list. */ onpick?: () => void } = $props();
  let find = $state('');
  let renaming = $state<{ id: string; title: string } | null>(null);
  let removing = $state<{ id: string; title: string } | 'all' | null>(null);
  const shown = $derived(chats.list.filter((c) => c.title.toLowerCase().includes(find.trim().toLowerCase())));

  function open(id: string) {
    go('chat', id);
    onpick?.();
  }
  async function rename(e: SubmitEvent) {
    e.preventDefault();
    if (!renaming?.title.trim()) return;
    await renameChat(renaming.id, renaming.title.trim());
    renaming = null;
  }
  async function remove() {
    const r = removing;
    removing = null;
    if (r === 'all') await deleteAllChats();
    else if (r) await deleteChat(r.id);
    if (!chats.current) go('chat');
  }
</script>

<div class="list">
  <Button variant="primary" onclick={() => open('')}>{#snippet icon()}<Plus />{/snippet}New conversation</Button>
  {#if chats.list.length > 6}<input class="c-input" type="search" bind:value={find} placeholder="Find a conversation" aria-label="Find a conversation" />{/if}
  <ul>
    {#each shown as c (c.id)}
      <li class:on={chats.current?.id === c.id}>
        <a href="#/chat/{c.id}" onclick={() => onpick?.()} aria-current={chats.current?.id === c.id ? 'page' : undefined}>
          <span class="c-trim">{c.title || 'New conversation'}</span>
          <small>{fmtAgo(new Date(c.updated))}</small>
        </a>
        <Menu label="More for {c.title || 'this conversation'}" items={[
          { label: 'Rename', icon: Pencil, run: () => (renaming = { id: c.id, title: c.title }) },
          { label: 'Delete…', icon: Trash2, danger: true, run: () => (removing = { id: c.id, title: c.title }) },
        ]} />
      </li>
    {:else}
      <li class="none">{chats.list.length ? 'Nothing by that name.' : 'Conversations you have are kept here, on the gateway, for you alone.'}</li>
    {/each}
  </ul>
  {#if chats.list.length > 1}<button class="c-link all" onclick={() => (removing = 'all')}>Delete all conversations…</button>{/if}
</div>

<Dialog bind:open={() => !!renaming, (v) => { if (!v) renaming = null; }} label="Rename the conversation">
  {#if renaming}
    <form class="c-stack" onsubmit={rename}>
      <h2>Rename the conversation</h2>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="c-input" bind:value={renaming.title} maxlength="80" aria-label="Its name" autofocus />
      <div class="c-row end"><Button variant="ghost" type="button" onclick={() => (renaming = null)}>Cancel</Button><Button variant="primary" type="submit" disabled={!renaming.title.trim()}>Rename</Button></div>
    </form>
  {/if}
</Dialog>

<Dialog bind:open={() => !!removing, (v) => { if (!v) removing = null; }} label="Delete" danger>
  {#if removing}
    <div class="c-stack">
      <h2>{removing === 'all' ? `Delete all ${chats.list.length} conversations?` : `Delete “${removing.title || 'this conversation'}”?`}</h2>
      <p class="muted">{removing === 'all' ? 'They are' : 'It is'} removed from the gateway for good. This can't be undone.</p>
      <div class="c-row end"><Button variant="ghost" onclick={() => (removing = null)}>Keep</Button><Button variant="danger" onclick={remove}>Delete</Button></div>
    </div>
  {/if}
</Dialog>

<style>
  .list { display: flex; flex-direction: column; gap: 12px; min-height: 0; height: 100%; }
  ul { list-style: none; margin: 0 -6px; padding: 0; display: flex; flex-direction: column; gap: 1px; overflow-y: auto; flex: 1; min-height: 0; }
  li { display: flex; align-items: center; gap: 2px; border-radius: 9px; padding-right: 2px; }
  li:hover { background: var(--hover); }
  li.on { background: var(--accent-soft); }
  li a { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; padding: 8px 10px; color: var(--text); font-size: 0.9rem; }
  li a:hover { text-decoration: none; }
  li.on a { font-weight: 600; }
  li small { color: var(--text-faint); font-size: 0.8rem; font-weight: 400; }
  .none { padding: 8px 10px; color: var(--text-faint); font-size: 0.867rem; line-height: 1.5; }
  .none:hover { background: none; }
  .all { align-self: flex-start; color: var(--text-faint); font-weight: 500; }
  .all:hover { color: var(--bad); }
  .end { justify-content: flex-end; }
  h2 { font-size: 1.134rem; font-weight: 600; }
</style>
