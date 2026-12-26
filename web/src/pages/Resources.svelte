<script lang="ts">
  // What the server uses, over a day or a week, and what each app uses now.
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Meter from '../lib/components/Meter.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import UsageChart from '../lib/usage/UsageChart.svelte';
  import { getUsage } from '../lib/usage/api';
  import type { Sample } from '../lib/usage/series';
  import { mode } from '../lib/api.svelte';
  import { fmtBytes } from '../lib/format';
  import { live } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { toast } from '../lib/state/ui.svelte';
  import { clock, fmtAgo } from '../lib/time.svelte';

  let samples = $state.raw<Sample[] | null>(null);
  let hours = $state(24);
  // Again with each report.
  $effect(() => { void power.lastSnapshot.getTime(); getUsage().then((l) => (samples = l), (e) => toast((e as Error).message, 'warn')); });

  const to = $derived(Math.floor(clock.now / 1000));
  const from = $derived(to - hours * 3600);
  const u = $derived(live.usage);
  const pct = (v: number) => `${v < 10 && v % 1 ? v.toFixed(1) : Math.round(v)}%`;
  const rate = (v: number) => `${fmtBytes(v, true, true)}/s`;
  const mem = (v: number) => fmtBytes(v, true);
  const apps = $derived(live.containers.filter((c) => c.memMb || c.cpu !== null).sort((a, b) => b.memMb - a.memMb));
  const most = $derived(Math.max(1, ...apps.map((c) => c.memMb)));
  const heat = $derived((samples ?? []).some((s) => s.h !== undefined));
</script>

<div class="c-page">
  <PageHead title="Resources" lede={power.lastSnapshot.getTime() ? `Last report ${fmtAgo(power.lastSnapshot)}.` : undefined} info="Each figure is the average since the report before, usually five minutes. A gap is time asleep.">
    {#snippet actions()}<Segmented label="How far back" bind:value={hours} options={[{ value: 24, label: '24 hours' }, { value: 168, label: '7 days' }]} />{/snippet}
  </PageHead>

  {#if samples && !samples.length && !u}
    <Card><p class="muted">No figures yet. They come with the reports of an up to date CirrusUX on {mode.server}.</p></Card>
  {:else if samples}
    <Card><UsageChart title="Processor" {samples} {from} {to} top={100} fmt={pct} lines={[{ name: 'Processor', pick: (s) => s.c }]} /></Card>
    <Card>
      <UsageChart title={u ? `Memory, of ${mem(u.memTotal)}` : 'Memory'} {samples} {from} {to} top={u?.memTotal} fmt={mem} lines={[{ name: 'Memory', pick: (s) => s.m }]} />
      {#if u?.swapUsed}<p class="muted c-small">{mem(u.swapUsed)} more is on the disk (swap).</p>{/if}
    </Card>
    <Card><UsageChart title="Network" {samples} {from} {to} fmt={rate} lines={[{ name: 'In', pick: (s) => s.i }, { name: 'Out', pick: (s) => s.o, tone: 'sleep' }]} /></Card>
    {#if heat}<Card><UsageChart title="Temperature" {samples} {from} {to} top={100} fmt={(v) => `${Math.round(v)}°C`} lines={[{ name: 'Temperature', pick: (s) => s.h }]} /></Card>{/if}
  {/if}

  {#if apps.length}
    <Card title="Apps" subtitle="From the last report, the most memory first." info="Processor is a share of the whole machine. Memory leaves out files kept only for speed.">
      <div class="c-scroll"><table class="c-table" style:--min-table="620px">
        <thead><tr><th scope="col">Container</th><th scope="col">Memory</th><th scope="col"><span class="sr-only">Compared</span></th><th scope="col">Processor</th><th scope="col">In</th><th scope="col">Out</th></tr></thead>
        <tbody>
          {#each apps as c (c.id)}
            <tr>
              <th scope="row"><span class="c-item"><span>{c.app}</span>{#if c.app !== c.name}<span><code>{c.name}</code></span>{/if}</span></th>
              <td class="num">{mem(c.memMb * 1e6)}</td><td class="m"><Meter value={c.memMb} max={most} label="{c.app}: memory" /></td>
              <td class="num">{c.cpu === null ? '–' : pct(c.cpu)}</td>
              <td class="num">{c.netIn === null ? '–' : rate(c.netIn)}</td><td class="num">{c.netOut === null ? '–' : rate(c.netOut)}</td>
            </tr>
          {/each}
        </tbody>
      </table></div>
    </Card>
  {/if}
</div>

<style>
  .m { width: 26%; }
  td.num { white-space: nowrap; }
</style>
