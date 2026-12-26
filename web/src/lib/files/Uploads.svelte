<script lang="ts">
  // Files on their way to the server from this browser.
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import Meter from '../components/Meter.svelte';
  import { fmtBytes } from '../format';
  import { Check, CircleX, X } from '../icons';
  import { fm } from './manager.svelte';
  const going = $derived(fm.sending.filter((s) => s.state === 'going' || s.state === 'waiting').length);
</script>

{#if fm.sending.length}
  <Card title={going ? `Sending ${going === 1 ? '1 file' : `${going} files`}` : 'Sent'} subtitle={going ? 'Keep this tab open until they are there.' : undefined}>
    {#snippet actions()}{#if !going}<Button size="sm" variant="ghost" onclick={() => (fm.sending = [])}>Clear</Button>{/if}{/snippet}
    <ul class="c-list">
      {#each fm.sending as s}
        <li>
          <div class="c-item"><span>{s.name}</span><span>{s.error ?? `${fmtBytes(s.size, true, true)} to ${s.to.slice(0, s.to.lastIndexOf('/'))}`}</span></div>
          {#if s.state === 'done'}<Badge tone="ok">{#snippet icon()}<Check size={12} />{/snippet}Done</Badge>
          {:else if s.state === 'failed'}<Badge tone="bad">{#snippet icon()}<CircleX size={12} />{/snippet}Not sent</Badge>
          {:else}
            <div class="bar"><small>{s.state === 'waiting' ? 'Waiting' : `${s.size ? Math.floor((s.sent / s.size) * 100) : 100}%`}</small><Meter value={s.sent} max={s.size || 1} label="{s.name}: sent" /></div>
            <Button size="sm" variant="ghost" aria-label="Stop sending {s.name}" onclick={() => s.stop.abort()}>{#snippet icon()}<X />{/snippet}</Button>
          {/if}
        </li>
      {/each}
    </ul>
  </Card>
{/if}

<style>
  .bar { width: 160px; display: flex; flex-direction: column; gap: 5px; }
  small { color: var(--text-muted); }
</style>
