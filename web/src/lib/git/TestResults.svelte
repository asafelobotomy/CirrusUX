<script lang="ts">
  // What a build's tests and coverage say: the failures first, each with
  // whether it is new.
  import Badge from '../components/Badge.svelte';
  import Card from '../components/Card.svelte';
  import { fmtBuildTime } from './builds';
  import { coverageMove, failedBefore, percent, testsLine, type Comparison, type Reports } from './results';
  import { Info } from '../icons';

  let { reports, compared }: { reports: Reports; compared?: Comparison } = $props();
  const t = $derived(reports.tests);
  const c = $derived(reports.coverage);
  const move = $derived(c ? coverageMove(c, compared) : '');
  const secs = (s: number) => (s < 10 ? `${s.toFixed(1)} s` : fmtBuildTime(s * 1000));
</script>

<Card title="Tests" tone={t?.failed ? 'bad' : undefined}>
  <dl class="sum">
    {#if t}
      <div><dt>Results</dt><dd class:bad={t.failed > 0}>{testsLine(t)}</dd>{#if t.seconds >= 0.1}<dd class="muted c-small">{secs(t.seconds)} in tests</dd>{/if}</div>
    {/if}
    {#if c}
      {@const low = !!c.min && (!c.total || (100 * c.covered) / c.total < c.min)}
      <div><dt>Coverage</dt><dd class:bad={low}>{percent(c)}%</dd>
        <dd class="muted c-small">{[move, c.min ? `at least ${c.min}% asked for` : ''].filter(Boolean).join(' · ') || `${c.covered.toLocaleString('en-GB')} of ${c.total.toLocaleString('en-GB')} lines`}</dd></div>
    {/if}
  </dl>

  {#if t?.failures?.length}
    <ul class="fails">
      {#each t.failures as f, i (i)}
        {@const before = failedBefore(i, compared)}
        <li>
          <details open={i < 3}>
            <summary><span class="c-item"><code>{f.name}</code>{#if f.suite}<span>{f.suite}</span>{/if}</span>{#if before}<Badge tone={before.fresh ? 'bad' : 'neutral'}>{before.fresh ? 'New' : 'Seen before'}</Badge>{/if}</summary>
            {#if f.message}<pre>{f.message}</pre>{:else}<p class="muted c-small">It gave no message. The log may say more.</p>{/if}
            {#if before}<p class="muted c-small">{before.text}.</p>{/if}
          </details>
        </li>
      {/each}
    </ul>
    {#if t.failed > t.failures.length}<p class="muted c-small">The first {t.failures.length} of {t.failed.toLocaleString('en-GB')} are listed.</p>{/if}
  {/if}
  {#if t?.slowest?.length}
    <details class="slow">
      <summary>Slowest tests</summary>
      <ul class="c-list">{#each t.slowest as s, i (i)}<li><div class="c-item"><code>{s.name}</code><span>{s.suite}</span></div><span class="muted c-small nw">{secs(s.seconds ?? 0)}</span></li>{/each}</ul>
    </details>
  {/if}
  {#if reports.problem}<p class="c-note"><Info />Not everything could be read: {reports.problem}.</p>{/if}
</Card>

<style>
  .sum { margin: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 16px; }
  .sum dt { font-size: 0.767rem; font-weight: 600; letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-faint); margin-bottom: 4px; }
  .sum dd { margin: 0; } .sum .bad { color: var(--bad); font-weight: 600; }
  .fails { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .fails li { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 10px 14px; min-width: 0; }
  .fails summary { display: flex; align-items: center; gap: 12px; cursor: pointer; } .fails .c-item { flex: 1 1 0; }
  .fails code, .slow code { overflow-wrap: anywhere; }
  pre { margin: 10px 0 0; padding: 10px 12px; max-height: 320px; overflow: auto; background: var(--bg); border-radius: var(--radius-sm); font-family: var(--font-mono); font-size: 0.834rem; line-height: 1.55; white-space: pre-wrap; overflow-wrap: anywhere; }
  .fails p { margin: 8px 0 0; }
  .slow summary { cursor: pointer; color: var(--text-muted); } .slow ul { margin-top: 8px; }
  .nw { white-space: nowrap; }
</style>
