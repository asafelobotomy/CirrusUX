<script lang="ts">
  // Edit Home: which sections Home shows and in what order, and boards
  // of widgets for anyone who wants pages of their own.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Toggle from '../components/Toggle.svelte';
  import { ArrowDown, ArrowUp, Plus, Trash2 } from '../icons';
  import { addBoard, addTemplate, boards, removeBoard, TEMPLATES } from '../state/layout.svelte';
  import { settings } from '../state/settings.svelte';
  import { ui } from '../state/ui.svelte';
  import { isOn, moveSection, sections, setOn } from './sections';

  let { open = $bindable(false) }: { open?: boolean } = $props();
  let name = $state('');
  const list = $derived(sections());

  function make(id?: string) {
    if (id) addTemplate(id);
    else {
      addBoard(name.trim() || 'My board');
      ui.editLayout = true;
    }
    name = '';
    open = false;
  }
</script>

<Dialog bind:open label="Edit Home">
  <div class="c-stack">
    <div><h2>Edit Home</h2><p class="muted c-small">Choose what to show, and in what order.</p></div>
    <ul class="c-list">
      {#each list as s, i (s.id)}
        <li>
          <div class="c-grow"><Toggle bind:checked={() => isOn(s.id), (v) => setOn(s.id, v)} label={s.label} hint={s.hint} /></div>
          <Button size="sm" variant="ghost" label="Move up" aria-label="Move {s.label} up" disabled={i === 0} onclick={() => moveSection(s.id, -1)}>{#snippet icon()}<ArrowUp />{/snippet}</Button>
          <Button size="sm" variant="ghost" label="Move down" aria-label="Move {s.label} down" disabled={i === list.length - 1} onclick={() => moveSection(s.id, 1)}>{#snippet icon()}<ArrowDown />{/snippet}</Button>
        </li>
      {/each}
    </ul>

    <div><h3>Boards</h3><p class="muted c-small">Extra pages of widgets that you arrange.</p></div>
    {#if boards.list.length}
      <ul class="c-list">
        {#each boards.list as b (b.id)}
          <li><div class="c-item"><span>{b.name}</span></div><Button size="sm" variant="danger" label="Remove" aria-label="Remove {b.name}" onclick={() => removeBoard(b.id)}>{#snippet icon()}<Trash2 />{/snippet}</Button></li>
        {/each}
      </ul>
    {/if}
    <form class="c-row" onsubmit={(e) => { e.preventDefault(); make(); }}>
      <input class="c-input name" bind:value={name} placeholder="New board name" aria-label="New board name" />
      <Button type="submit">{#snippet icon()}<Plus />{/snippet}Empty board</Button>
      {#each TEMPLATES as t (t.id)}<Button variant="ghost" onclick={() => make(t.id)}>{t.name}</Button>{/each}
    </form>

    <div class="c-between">
      <Button variant="ghost" onclick={() => (settings.home = { order: [], hidden: [] })}>Reset</Button>
      <Button variant="primary" onclick={() => (open = false)}>Done</Button>
    </div>
  </div>
</Dialog>

<style>
  h2 { font-size: 1.2rem; }
  h3 { font-size: 1rem; }
  .name { flex: 1 1 160px; width: auto; }
</style>
