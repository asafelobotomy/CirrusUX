<script lang="ts">
  // How much moved on each of the last seven days: received below, sent on
  // top. The numbers are in a table for screen readers, and on hover.
  import { fmtBytes } from '../format';
  import { mode } from '../api.svelte';
  import type { Day } from './transfers';
  let { days }: { days: Day[] } = $props();
  const max = $derived(Math.max(1, ...days.map((d) => d.received + d.sent)));
  const name = (d: Date, weekday: 'short' | 'long') => new Intl.DateTimeFormat('en-GB', { weekday, timeZone: mode.tz }).format(d);
  const h = (n: number) => (n ? Math.max(3, (n / max) * 116) : 0);
</script>

<div class="chart" aria-hidden="true">
  {#each days as d (d.start.getTime())}
    <div class="day" title="{name(d.start, 'long')}: {fmtBytes(d.received, true, true)} received, {fmtBytes(d.sent, true, true)} sent">
      <div class="bar">{#if d.sent}<i class="sent" style:height="{h(d.sent)}px"></i>{/if}{#if d.received}<i class="got" style:height="{h(d.received)}px"></i>{/if}{#if !d.files}<i class="nil"></i>{/if}</div>
      <span>{name(d.start, 'short')}</span>
    </div>
  {/each}
</div>
<div class="key c-small" aria-hidden="true"><span><i class="got"></i>Received</span><span><i class="sent"></i>Sent</span></div>
<table class="sr-only"><caption>Moved each day</caption><thead><tr><th>Day</th><th>Received</th><th>Sent</th></tr></thead><tbody>{#each days as d}<tr><th>{name(d.start, 'long')}</th><td>{fmtBytes(d.received, true, true)}</td><td>{fmtBytes(d.sent, true, true)}</td></tr>{/each}</tbody></table>

<style>
  .chart { display: grid; grid-template-columns: repeat(7, 1fr); gap: 6px; }
  .day { display: flex; flex-direction: column; align-items: center; gap: 7px; border-radius: 8px; }
  .day:hover { background: var(--hover); }
  .bar { height: 124px; width: 100%; max-width: 34px; display: flex; flex-direction: column; justify-content: flex-end; gap: 2px; }
  .bar i { display: block; border-radius: 4px 4px 0 0; }
  .bar .sent + .got { border-radius: 0; }
  .got { background: var(--accent); }
  .sent { background: var(--sleep); }
  .nil { height: 2px; background: var(--border-strong); }
  .day span { font-size: 0.8rem; color: var(--text-muted); }
  .key { display: flex; gap: 16px; color: var(--text-muted); }
  .key span { display: inline-flex; align-items: center; gap: 7px; }
  .key i { width: 10px; height: 10px; border-radius: 3px; }
</style>
