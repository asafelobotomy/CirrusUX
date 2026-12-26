<script lang="ts">
  // The builds of one commit of a pull request: the newest under each
  // pipeline, with what its tests and coverage say.
  import BuildBadge from './BuildBadge.svelte';
  import type { BuildRun } from './builds';
  import { percent, testsLine } from './results';
  import { gitHref } from './diff';
  import { fmtAgo } from '../time.svelte';

  let { repo, runs, of }: { repo: string; runs: BuildRun[]; of: string } = $props();
  const said = (b: BuildRun) =>
    [b.reports?.tests ? testsLine(b.reports.tests) : '', b.reports?.coverage?.total ? `${percent(b.reports.coverage)}% covered` : ''].filter(Boolean).join(' · ');
</script>

<ul class="c-list">
  {#each runs as b (b.id)}
    <li>
      <div class="c-item">
        <a href={gitHref({ repo, tab: 'build', build: b.id })}>{b.file || 'build'}</a>
        <span>Build of {of} · {fmtAgo(new Date(b.created))}{said(b) ? ` · ${said(b)}` : ''}</span>
      </div>
      <BuildBadge state={b.state} />
    </li>
  {/each}
</ul>

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
</style>
