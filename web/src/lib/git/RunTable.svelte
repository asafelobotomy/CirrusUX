<script lang="ts">
  // Builds in a table, newest first. Used for every repository and for one.
  // A narrow screen shows only the first column without scrolling sideways,
  // so each row starts with a mark for how the build ended.
  import BuildBadge from './BuildBadge.svelte';
  import BuildIcon from './BuildIcon.svelte';
  import StepBars from './StepBars.svelte';
  import { gitHref } from './diff';
  import { startedBy, took, type BuildRun } from './builds';
  import { testsLine } from './results';
  import { fmtAgo, fmtDayTime, now } from '../time.svelte';
  let { runs, repo = true }: { runs: BuildRun[]; repo?: boolean } = $props();
</script>

<div class="c-scroll">
  <table class="c-table" style="--min-table: {repo ? 800 : 680}px">
    <thead><tr><th>Build</th>{#if repo}<th>Repository</th>{/if}<th>Branch</th><th>Steps</th><th>Result</th><th>Took</th><th class="r">Started</th></tr></thead>
    <tbody>
      {#each runs as b (b.id)}
        <tr>
          <th scope="row"><span class="phone"><BuildIcon state={b.state} size={15} /></span><a href={gitHref({ repo: b.repo, tab: 'build', build: b.id })}>{b.subject || 'Build'}</a><small><code>{b.commit.slice(0, 8)}</code>{b.file && b.file !== 'build' ? ` · ${b.file}` : ''} · {startedBy(b)}</small></th>
          {#if repo}<td><a class="q" href={gitHref({ repo: b.repo, tab: 'files' })}><code>{b.repo}</code></a></td>{/if}
          <td><code>{b.ref}</code></td>
          <td><StepBars steps={b.steps} /></td>
          <td><BuildBadge state={b.state} />{#if b.reports?.tests}<small>{testsLine(b.reports.tests)}</small>{/if}</td>
          <td class="nw">{took(b.started, b.finished, now()) || '–'}</td>
          <td class="r nw" title={fmtDayTime(new Date(b.created))}>{fmtAgo(new Date(b.created))}</td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
  small { display: block; font-weight: 400; color: var(--text-faint); font-size: 0.834rem; }
  .nw { white-space: nowrap; }
  /* On a phone the Result column is off to the side: the row says how it ended. */
  .phone { display: none; margin-right: 6px; vertical-align: -2px; }
  @media (max-width: 640px) { .phone { display: inline-flex; } }
</style>
