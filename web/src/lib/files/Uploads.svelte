<script lang="ts">
  // What this browser has going: uploads, copies and moves.
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import Meter from '../components/Meter.svelte';
  import { fmtBytes } from '../format';
  import { Check, CircleX, X } from '../icons';
  import { fm } from './manager.svelte';
  const DOES = { upload: ['Sending', 'Not sent'], copy: ['Copying', 'Not copied'], move: ['Moving', 'Not moved'] };
  const busy = $derived(fm.sending.filter((s) => s.state === 'going' || s.state === 'waiting'));
  const going = $derived(busy.length);
  const does = $derived(busy.every((s) => s.what === busy[0].what) && going ? DOES[busy[0].what][0] : 'Working on');
</script>

{#if fm.sending.length}
  <Card title={going ? `${does} ${going === 1 ? busy[0].name : `${going} things`}` : 'Finished'} subtitle={going ? 'Keep this tab open, or it stops.' : undefined}>
    {#snippet actions()}{#if !going}<Button size="sm" variant="ghost" onclick={() => (fm.sending = [])}>Clear</Button>{/if}{/snippet}
    <ul class="c-list">
      {#each fm.sending as s}
        <li>
          <div class="c-item"><span>{s.name}</span><span>{s.error ?? `${s.size ? `${fmtBytes(s.size, true, true)} ` : ''}to ${s.to.slice(0, s.to.lastIndexOf('/'))}`}</span></div>
          {#if s.state === 'done'}<Badge tone="ok">{#snippet icon()}<Check size={12} />{/snippet}Done</Badge>
          {:else if s.state === 'failed'}<Badge tone="bad">{#snippet icon()}<CircleX size={12} />{/snippet}{DOES[s.what][1]}</Badge>
          {:else}
            <div class="bar"><small>{s.state === 'waiting' ? 'Waiting' : `${s.size ? `${Math.min(100, Math.floor((s.sent / s.size) * 100))}%` : s.what === 'upload' ? '100%' : 'Counting'}`}</small><Meter value={s.sent} max={s.size || 1} label="{s.name}: done" /></div>
            <Button size="sm" variant="ghost" label="Stop" aria-label="Stop {s.name}" onclick={() => s.stop.abort()}>{#snippet icon()}<X />{/snippet}</Button>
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
