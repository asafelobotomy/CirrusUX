<script lang="ts">
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import ChangeRow from '../activity/ChangeRow.svelte';
  import { live } from '../state/live.svelte';
  import { go } from '../state/ui.svelte';
</script>

<Card title="Latest changes" subtitle="Every change is written down, and most can be undone.">
  {#snippet actions()}<Button size="sm" variant="ghost" onclick={() => go('activity')}>All activity</Button>{/snippet}
  {#if live.changelog.length}
    <ul class="c-list">{#each live.changelog.slice(0, 3) as e (e)}<ChangeRow entry={e} />{/each}</ul>
  {:else}
    <p class="muted">Nothing has changed yet.</p>
  {/if}
</Card>
