<script lang="ts">
  // All of a connected app's command, where Activity's line has its start.
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import { api } from '../api.svelte';

  let { id }: { id: string } = $props();
  let open = $state(false);
  const load = () => api<{ command: string; input?: string }>(`/api/changelog/${id}`);
</script>

<Button size="sm" onclick={() => (open = true)}>Show all…</Button>
<Dialog bind:open label="Full command" wide>
  <div class="c-tight">
    <h2>Full command</h2>
    {#await load()}
      <p class="muted">Loading…</p>
    {:then c}
      <pre class="c-pre">{c.command}</pre>
      {#if c.input}<h3>Input</h3><pre class="c-pre">{c.input}</pre>{/if}
    {:catch e}
      <p>{e instanceof Error ? e.message : String(e)}</p>
    {/await}
    <div><Button onclick={() => (open = false)}>Close</Button></div>
  </div>
</Dialog>
