<script lang="ts">
  // For a page that can only show the server as it is now, while it sleeps
  // or doesn't answer.
  import Button from './Button.svelte';
  import Card from './Card.svelte';
  import IconTile from './IconTile.svelte';
  import { mode } from '../api.svelte';
  import { power } from '../state/power.svelte';
  import { confirmWake } from '../state/actions';
  import { Moon, Sun, TriangleAlert } from '../icons';
  let { what }: { /** "Files are", "Logs are": what waits. */ what: string } = $props();
  const away = $derived(power.state === 'unreachable');
</script>

<Card tone={away ? 'warn' : 'sleep'}>
  <div class="c-row">
    <IconTile tone={away ? 'warn' : 'sleep'} size={44}>{#if away}<TriangleAlert />{:else}<Moon />{/if}</IconTile>
    <div class="c-item"><span>{away ? `${mode.server} isn't reporting` : power.state === 'waking' ? `${mode.server} is waking up` : `${mode.server} is asleep`}</span><span>{away ? 'This page opens when it answers.' : power.state === 'waking' ? 'This page opens in a moment.' : `${what} only available while it's awake.`}</span></div>
    {#if power.state === 'asleep' && mode.wake}<Button variant="primary" onclick={() => confirmWake()}>{#snippet icon()}<Sun />{/snippet}Wake…</Button>{/if}
  </div>
</Card>
