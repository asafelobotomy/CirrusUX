<script lang="ts">
  // Commands kept for later. Choosing one types it; Enter still runs it.
  import Drawer from '../components/Drawer.svelte';
  import Button from '../components/Button.svelte';
  import { settings } from '../state/settings.svelte';
  import { Bookmark, Plus, Trash2 } from '../icons';
  let { open = $bindable(false), usable, onpick }: { open?: boolean; /** A terminal is there to type into. */ usable: boolean; onpick: (text: string) => void } = $props();
  let name = $state('');
  let text = $state('');
  const list = $derived(settings.terminal.saved);

  function add(e: SubmitEvent): void {
    e.preventDefault();
    const t = text.trim();
    if (!t) return;
    settings.terminal.saved.push({ name: name.trim() || t.slice(0, 40), text: t });
    name = text = '';
  }
</script>

<Drawer bind:open title="Saved commands" subtitle="Choosing one types it. You press Enter.">
  {#snippet icon()}<Bookmark size={18} />{/snippet}
  {#if !list.length}<p class="muted none">No saved commands yet.</p>{/if}
  <ul>
    {#each list as c, i (i)}
      <li>
        <button type="button" class="pick" disabled={!usable} onclick={() => onpick(c.text)}><strong>{c.name}</strong><span class="mono">{c.text}</span></button>
        <Button variant="ghost" size="sm" label="Remove" aria-label="Remove {c.name}" onclick={() => settings.terminal.saved.splice(i, 1)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
      </li>
    {/each}
  </ul>
  <form onsubmit={add}>
    <label class="c-field">Command<input class="c-input mono" bind:value={text} maxlength="2000" placeholder="df -h" autocapitalize="none" autocomplete="off" spellcheck="false" />
      <small>Saved with your panel settings. Leave passwords out.</small></label>
    <label class="c-field">Name<input class="c-input" bind:value={name} maxlength="60" placeholder="Free space" /></label>
    <div><Button type="submit" disabled={!text.trim()}>{#snippet icon()}<Plus />{/snippet}Add command</Button></div>
  </form>
</Drawer>

<style>
  .none { padding: 16px 0 4px; }
  ul { list-style: none; margin: 0; padding: 8px 0; }
  li { display: flex; align-items: center; gap: 6px; border-bottom: 1px solid var(--border); }
  .pick { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; padding: 10px 8px; border: 0; border-radius: 8px; background: none; color: var(--text); text-align: left; }
  .pick:hover:not(:disabled) { background: var(--hover); }
  .pick:disabled { opacity: 0.6; }
  .pick .mono { color: var(--text-muted); font-size: 0.834rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  form { display: flex; flex-direction: column; gap: 14px; padding-top: 14px; }
</style>
