<script lang="ts">
  import Card from '../components/Card.svelte';
  import { MessageCircle } from '../icons';
  import { askAssistant, suggestions } from '../state/assistant.svelte';
</script>

<Card title="Ask in plain words" subtitle="The assistant reads summaries only. Addresses and paths are masked.">
  <div class="c-tight">
    {#each suggestions().slice(0, 4) as q (q)}
      <button onclick={() => askAssistant(q)}><MessageCircle size={16} />{q}</button>
    {/each}
  </div>
</Card>

<style>
  button { display: flex; align-items: center; gap: 10px; min-height: 42px; padding: 8px 12px; text-align: left; border-radius: var(--radius-sm); border: 1px solid var(--border); background: var(--surface-2); }
  button:hover { border-color: var(--border-strong); }
  button :global(svg) { color: var(--accent); flex: none; }
</style>
