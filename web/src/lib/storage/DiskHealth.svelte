<script lang="ts">
  // Each disk's own word on its health. Asked every six hours at most, and
  // never of a disk that is asleep.
  import Badge from '../components/Badge.svelte';
  import Card from '../components/Card.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { HardDrive, Info } from '../icons';
  import { fmtBytes } from '../format';
  import { has, mode } from '../api.svelte';
  import { live } from '../state/live.svelte';
  import { fmtAgo } from '../time.svelte';
  import { age, diskName, HEALTH, KIND, silentWhy, unusedDisks, unusedLine, type Disk } from './disks';

  const facts = (d: Disk) =>
    [KIND[d.kind], fmtBytes(d.bytes), d.device, d.serial && `serial …${d.serial}`, d.tempC && `${d.tempC}°C`, d.hours && `on for ${age(d.hours)}`, d.worn !== undefined && `${d.worn}% worn`].filter(Boolean).join(' · ');
  const why = $derived(silentWhy(live.disks));
  const unused = $derived(unusedDisks(live.disks));
  const INFO = 'Each disk watches itself (SMART). It is asked every six hours, and never woken for it. A healthy disk can still fail without warning, so keep backups.';
</script>

{#if has('disks')}
  <Card title="Disk health" subtitle={why} info={INFO}>
    {#if live.disks.length}
      <ul class="c-list">
        {#each live.disks as d (d.device)}
          {@const h = HEALTH[d.health]}
          <li>
            <IconTile tone={h.tone}><HardDrive /></IconTile>
            <div class="c-item">
              <span>{diskName(d)}</span>
              {#if d.health === 'failing'}<span class="c-bad">It expects to fail soon. Back up what is on it and replace it.</span>{/if}
              {#each d.problems ?? [] as p (p.kind)}<span class="c-warn">{p.text}</span>{/each}
              <span>{facts(d)}</span>
              {#if d.asleep}<span>{d.readAt ? `Asleep. Read ${fmtAgo(new Date(d.readAt))}.` : 'Asleep, not read yet.'}</span>
              {:else if d.note && !why}<span>{d.note}</span>{/if}
              {#if d.unused}<span>Not in use: nothing on it is mounted.</span>{/if}
            </div>
            <Badge tone={h.tone}>{h.word}</Badge>
          </li>
        {/each}
      </ul>
    {/if}
    {#if unused.length}
      <p class="c-note"><Info /><span>{unusedLine(unused, fmtBytes)} CirrusUX doesn't format or mount disks: see docs/FILES.md, "To add a drive".</span></p>
    {/if}
  </Card>
{:else if mode.live}
  <Card title="Disk health" subtitle="To be told when a disk starts to fail, run this on {mode.server}:"><CodeLine text="sudo cirrusux-setup apply disks" /></Card>
{/if}
