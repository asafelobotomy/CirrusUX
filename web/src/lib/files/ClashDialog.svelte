<script lang="ts">
  // Names that are taken where something is copied or moved to. Nothing is
  // ever overwritten, so there are two ways to go on.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { moves } from './moves.svelte';
  const q = $derived(moves.clash);
</script>

<Dialog bind:open={() => !!q, (v) => { if (!v) q?.answer(''); }} label="Names that are taken">
  {#if q}
    <div class="c-stack">
      <h2>{q.names.length === 1 ? `${q.names[0]} is there already` : `${q.names.length} names are taken`}</h2>
      <p class="muted">In <span class="mono">{q.to}</span>. Nothing there is overwritten.</p>
      {#if q.names.length > 1}<ul>{#each q.names.slice(0, 6) as n}<li>{n}</li>{/each}{#if q.names.length > 6}<li>and {q.names.length - 6} more</li>{/if}</ul>{/if}
      <p class="c-small muted"><b>Keep both</b> adds a number to the new name. <b>Skip</b> leaves {q.names.length === 1 ? 'it' : 'these'} where {q.names.length === 1 ? 'it is' : 'they are'}.</p>
      <div class="c-end end"><Button onclick={() => q.answer('')}>Cancel</Button><Button onclick={() => q.answer('skip')}>Skip</Button><Button variant="primary" onclick={() => q.answer('both')}>Keep both</Button></div>
    </div>
  {/if}
</Dialog>

<style>
  ul { margin: 0; padding-left: 20px; font-size: 0.9rem; overflow-wrap: anywhere; }
  .end { justify-content: flex-end; }
</style>
