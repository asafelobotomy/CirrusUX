<script lang="ts">
  // A plain list of commits, newest first, each linked to its page.
  import BuildBadge from './BuildBadge.svelte';
  import type { Commit } from './api';
  import type { BuildRun } from './builds';
  import { gitHref } from './diff';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { GitCommit } from '../icons';

  let { repo, commits, runs = [] }: { repo: string; commits: Commit[]; runs?: BuildRun[] } = $props();
</script>

<ul class="c-list">
  {#each commits as c (c.sha)}
    {@const run = runs.find((b) => b.commit === c.sha)}
    <li>
      <span class="muted ic"><GitCommit size={16} /></span>
      <div class="c-item"><a href={gitHref({ repo, tab: 'commit', sha: c.sha })}>{c.subject}</a><span title={fmtDayTime(new Date(c.time))}>{c.author} · {fmtAgo(new Date(c.time))}</span></div>
      <div class="c-end">{#if run}<a href={gitHref({ repo, tab: 'build', build: run.id })}><BuildBadge state={run.state} /></a>{/if}<code class="faint">{c.sha.slice(0, 8)}</code></div>
    </li>
  {/each}
</ul>

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
  .ic { display: inline-flex; }
</style>
