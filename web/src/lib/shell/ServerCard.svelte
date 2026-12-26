<script lang="ts">
  // The server's state, at the top of every page's menu.
  import { mode, sleeps } from '../api.svelte';
  import { live } from '../state/live.svelte';
  import { power, powerLabel, powerLine, sleepsInMs } from '../state/power.svelte';
  import Meter from '../components/Meter.svelte';
  import StatusDot from '../components/StatusDot.svelte';
  import { ChevronRight, Moon } from '../icons';

  let { compact = false }: { compact?: boolean } = $props();
  const inMs = $derived(sleepsInMs());
  const idle = $derived(inMs === null ? 0 : 1 - Math.min(1, inMs / (live.idle.idleMin * 60_000)));
  const tone = $derived(power.state === 'awake' ? 'ok' : power.state === 'unreachable' ? 'warn' : 'info');
</script>

<a class="card {power.state}" class:compact href="#/home" aria-label="{mode.server}: {powerLine()}" title={compact ? `${mode.server}: ${powerLine()}` : undefined}>
  {#if power.state === 'asleep'}<span class="moon"><Moon size={14} /></span>{:else}<StatusDot {tone} pulse={power.state === 'waking'} />{/if}
  {#if !compact}
    <span class="name mono">{mode.server}</span>
    <span class="chev"><ChevronRight size={15} /></span>
    <span class="line num">{powerLine() || powerLabel(power.state)}</span>
    {#if sleeps() && inMs !== null}<span class="m"><Meter value={idle} tone="sleep" label="Idle time before sleep" /></span>{/if}
  {/if}
</a>

<style>
  .card {
    display: grid; grid-template-columns: auto 1fr auto; align-items: center; gap: 8px; padding: 12px;
    border-radius: calc(var(--radius) * 0.86); background: var(--surface-2); border: 1px solid var(--border); color: var(--text);
  }
  .card:hover { text-decoration: none; border-color: var(--border-strong); }
  .asleep { background: var(--sleep-soft); border-color: color-mix(in oklab, var(--sleep) 38%, transparent); }
  .unreachable { background: var(--warn-soft); }
  .compact { display: grid; grid-template-columns: auto; place-items: center; width: 44px; height: 44px; padding: 0; }
  .moon { color: var(--sleep); display: inline-flex; }
  .name { font-size: 0.867rem; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chev { color: var(--text-muted); display: inline-flex; }
  .line { grid-column: 1 / -1; font-size: 0.834rem; color: var(--text-muted); }
  .m { grid-column: 1 / -1; }
  .m :global(.meter) { height: 4px; }
</style>
