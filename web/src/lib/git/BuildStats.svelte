<script lang="ts">
  // The Builds page's figures, all counted from the builds the gateway keeps.
  import { mode } from '../api.svelte';
  import { clock, fmtDay, fmtDayTime } from '../time.svelte';
  import { allBuilds } from './allBuilds.svelte';
  import { today } from './activity.svelte';
  import { fmtBuildTime, isScheduled, perDay, scheduleWords, typical, worstStep } from './builds';
  import { addDays, dayIn, plural } from './people';

  const days = $derived(Array.from({ length: 14 }, (_, i) => addDays(today(), i - 13)));
  const bars = $derived(perDay(allBuilds.runs, days, (d) => dayIn(d, mode.tz)));
  const passed = $derived(bars.reduce((a, b) => a + b.passed, 0));
  const total = $derived(bars.reduce((a, b) => a + b.passed + b.failed, 0));
  const max = $derived(Math.max(2, ...bars.map((b) => b.passed + b.failed)));
  const recent = $derived(allBuilds.runs.filter((r) => (r.state === 'passed' || r.state === 'failed') && r.at.getTime() > clock.now - 90 * 86_400_000));
  const usual = $derived(typical(recent.filter((r) => !isScheduled(r))));
  const worst = $derived(worstStep(recent.slice(0, 50)));
  const next = $derived(allBuilds.pipelines.filter((p) => p.next && p.settings.onSchedule).sort((a, b) => a.next!.localeCompare(b.next!))[0]);
  const secrets = $derived(Object.values(allBuilds.secrets).flat());
</script>

<div class="stats">
  <section class="box wide">
    <span class="c-eyebrow">Last 14 days</span>
    <p class="big">{total ? `${passed} of ${total} passed` : 'No builds'}</p>
    <div class="chart" role="img" aria-label="Builds a day for 14 days: {passed} passed and {total - passed} failed">
      {#each bars as b (b.day)}
        <div class="col" title="{fmtDay(new Date(b.day + 'T12:00:00Z'))}: {b.passed} passed, {b.failed} failed">
          {#if b.failed}<i class="bad" style:height="{(b.failed / max) * 100}%"></i>{/if}
          {#if b.passed}<i class="ok" style:height="{(b.passed / max) * 100}%"></i>{/if}
          {#if !b.passed && !b.failed}<i class="nil"></i>{/if}
        </div>
      {/each}
    </div>
    <div class="ends"><span>14 days ago</span><span>Today</span></div>
    <div class="key"><span><i class="ok"></i>Passed</span><span><i class="bad"></i>Failed</span></div>
  </section>
  <section class="box"><span class="c-eyebrow">Typical build</span><p class="big">{usual ? fmtBuildTime(usual) : 'Not known yet'}</p><p class="muted c-small">{usual ? 'The middle one of those that passed' : 'It takes a build that passed'}</p></section>
  <section class="box"><span class="c-eyebrow">Next scheduled</span><p class="big">{next ? fmtDayTime(new Date(next.next!)) : 'Nothing planned'}</p><p class="muted c-small">{#if next}<code>{next.repo}</code> · {scheduleWords(next.schedule?.[0] ?? '')}{:else}No pipeline builds at set times{/if}</p></section>
  <section class="box"><span class="c-eyebrow">Most often fails</span><p class="big" class:mono={!!worst}>{worst?.step ?? 'Nothing'}</p><p class="muted c-small">{worst ? `${worst.n} of the last ${plural(Math.min(50, recent.length), 'build')}` : recent.length ? 'No step failed lately' : 'No builds to go by'}</p></section>
  <section class="box"><span class="c-eyebrow">Secrets</span><p class="big">{secrets.length ? `${secrets.length} set` : 'None'}</p><p class="muted c-small c-wrap">{#if secrets.length}<code>{secrets.slice(0, 2).join(', ')}{secrets.length > 2 ? '…' : ''}</code> · never given to push builds{:else}Set them in a repository's settings{/if}</p></section>
</div>

<style>
  .stats { display: grid; grid-template-columns: 1.6fr 1fr 1fr; gap: var(--space-4); }
  .box { display: flex; flex-direction: column; gap: 8px; min-width: 0; padding: 18px 20px; border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--card-bg, var(--surface)); }
  .wide { grid-row: span 2; }
  .big { font-size: 1.467rem; font-weight: 700; letter-spacing: -0.015em; line-height: 1.25; overflow-wrap: anywhere; }
  .big.mono { font-family: var(--font-mono); font-size: 1.334rem; }
  .chart { display: flex; align-items: flex-end; gap: 4px; height: 76px; margin-top: auto; }
  .col { flex: 1; height: 100%; display: flex; flex-direction: column; justify-content: flex-end; gap: 2px; }
  .col i { border-radius: 4px; min-height: 5px; }
  i.ok { background: var(--ok); } i.bad { background: var(--bad); }
  .col i.nil { height: 3px; min-height: 3px; background: var(--surface-3); }
  .ends { display: flex; justify-content: space-between; font-size: 0.767rem; color: var(--text-faint); }
  .key { display: flex; gap: 16px; font-size: 0.834rem; color: var(--text-muted); }
  .key span { display: inline-flex; align-items: center; gap: 6px; } .key i { width: 9px; height: 9px; border-radius: 3px; }
  @media (max-width: 1099px) { .stats { grid-template-columns: 1fr 1fr; } .wide { grid-column: 1 / -1; grid-row: auto; } }
  @media (max-width: 639px) { .box { padding: 16px; } .big { font-size: 1.2rem; } }
</style>
