<script lang="ts">
  // Every repository's builds: what runs now, what can run and what ran.
  import { onMount } from 'svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import BuildBadge from '../lib/git/BuildBadge.svelte';
  import BuildIcon from '../lib/git/BuildIcon.svelte';
  import BuildStats from '../lib/git/BuildStats.svelte';
  import CodeText from '../lib/git/CodeText.svelte';
  import Running from '../lib/git/Running.svelte';
  import RunBuild from '../lib/git/RunBuild.svelte';
  import RunTable from '../lib/git/RunTable.svelte';
  import { allBuilds, loadAllBuilds, loadPipelines } from '../lib/git/allBuilds.svelte';
  import { artifactsUrl, listRepos } from '../lib/git/api';
  import { today } from '../lib/git/activity.svelte';
  import { fmtBuildTime, isOver, isScheduled, pipelineFile, startsWords, typical, type Pipeline } from '../lib/git/builds';
  import { gitHref } from '../lib/git/diff';
  import { countWords, dayIn, plural } from '../lib/git/people';
  import { confirmRun } from '../lib/git/run';
  import { has, mode } from '../lib/api.svelte';
  import { live } from '../lib/state/live.svelte';
  import { fmtBytes } from '../lib/format';
  import { fmtDayTime } from '../lib/time.svelte';
  import { Download, Play, ShieldCheck } from '../lib/icons';

  const on = $derived(has('builds') || !mode.live);
  let repos = $state<string[]>([]);
  let picking = $state(false);
  let filter = $state<'all' | 'failed' | 'scheduled' | 'mine'>('all');
  let many = $state(10);

  onMount(() => {
    void loadPipelines();
    void loadAllBuilds();
    listRepos().then((l) => (repos = l.filter((r) => !r.empty).map((r) => r.name)), () => {});
  });
  // Close behind a running build, slower otherwise, and not in a hidden tab.
  $effect(() => {
    const busy = allBuilds.runs.some((r) => !isOver(r.state));
    const t = setInterval(() => document.visibilityState === 'visible' && void loadAllBuilds(), busy ? 3000 : 20_000);
    return () => clearInterval(t);
  });

  const running = $derived(allBuilds.runs.filter((r) => r.state === 'running').length);
  const failed = $derived(allBuilds.runs.filter((r) => r.state === 'failed' && dayIn(r.at, mode.tz) === today()).length);
  const title = $derived.by(() => {
    if (!allBuilds.loaded) return 'Builds';
    if (!allBuilds.runs.length) return 'No builds yet';
    const a = running ? `${countWords(running, 'build')} ${running === 1 ? 'is' : 'are'} running` : 'No build is running';
    return failed ? `${a}, ${countWords(failed, '', '').trim().toLowerCase()} failed today` : a;
  });
  const history = $derived(allBuilds.runs.filter((r) =>
    isOver(r.state) && (filter === 'all' || (filter === 'failed' && r.state === 'failed') || (filter === 'scheduled' && isScheduled(r)) || (filter === 'mine' && (r.who === mode.user || (!mode.live && r.who === 'you'))))));
  const kept = $derived(allBuilds.runs.filter((r) => r.artifacts && r.artifactsReady));
  const of = (p: Pipeline) => allBuilds.runs.filter((r) => r.repo === p.repo && (r.file || 'build') === p.name);
  const lim = $derived(live.buildLimits);
  const mb = (n: number) => (n >= 1024 ? `${+(n / 1024).toFixed(1)} GB` : `${n} MB`);
</script>

<div class="c-page">
  <PageHead {title}>
    Pipelines live in each repository under <code>.cirrus/</code>.
    {#snippet actions()}{#if on}<Button variant="primary" disabled={!repos.length} onclick={() => (picking = true)}>{#snippet icon()}<Play />{/snippet}Run build…</Button>{/if}{/snippet}
  </PageHead>

  {#if allBuilds.error}<p class="c-warn"><CodeText text={allBuilds.error} /></p>{/if}
  {#if !on}
    <Card title="Builds are off on {mode.server}" subtitle="To switch them on, set BUILDS=yes there (docs/BUILDS.md)." />
  {/if}
  {#if allBuilds.runs.length}<BuildStats />{/if}
  <Running />

  <Card title="Pipelines" subtitle="On default branches.">
    {#if allBuilds.pipelines.length}
      <div class="c-scroll">
        <table class="c-table" style="--min-table: 800px">
          <thead><tr><th>Pipeline</th><th>Repository</th><th>Starts</th><th>Last run</th><th>Usually takes</th><th><span class="sr-only">Run</span></th></tr></thead>
          <tbody>
            {#each allBuilds.pipelines as p (p.repo + '/' + p.name)}
              {@const runs = of(p)}
              {@const t = typical(runs)}
              <tr>
                <th scope="row">
                  <!-- On a phone the other columns are off to the side: which repository, how it last went, and Run stay here. -->
                  <span class="phone">{#if runs[0]}<BuildIcon state={runs[0].state} size={15} />{/if}<Button size="sm" variant="ghost" label="Run…" aria-label="Run {pipelineFile(p.name)} of {p.repo}" disabled={!on || !!p.error} onclick={() => confirmRun(p.repo, p.branch, p.name)}>{#snippet icon()}<Play />{/snippet}</Button></span>
                  <a href={gitHref({ repo: p.repo, tab: 'files', ref: p.branch, path: pipelineFile(p.name) })}><code>{pipelineFile(p.name)}</code></a>
                  <small><span class="phone-in"><code>{p.repo}</code>{' · '}</span>{#if p.error}<span class="c-warn">{p.error}</span>{:else}{plural(p.steps.length, 'step')}: {p.steps.join(', ')}{p.release ? ', then a release' : ''}{p.next && p.settings.onSchedule ? `. Next: ${fmtDayTime(new Date(p.next))}` : ''}{/if}</small></th>
                <td><code>{p.repo}</code></td>
                <td class="starts">{#each startsWords(p) as w (w)}<span>{w}</span>{/each}</td>
                <td>{#if runs[0]}<a href={gitHref({ repo: p.repo, tab: 'build', build: runs[0].id })}><BuildBadge state={runs[0].state} /></a>{:else}Never{/if}</td>
                <td>{t ? fmtBuildTime(t) : 'Not known yet'}</td>
                <td class="r"><Button size="sm" variant="ghost" label="Run…" aria-label="Run {pipelineFile(p.name)} of {p.repo}" disabled={!on || !!p.error} onclick={() => confirmRun(p.repo, p.branch, p.name)}>{#snippet icon()}<Play />{/snippet}</Button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="muted">No pipelines yet. Add <code>.cirrus/build.yml</code> to a repository:</p>
      <pre class="c-pre">steps:
  - name: test
    image: node:24
    commands:
      - npm ci
      - npm test</pre>
    {/if}
  </Card>

  {#if allBuilds.runs.length}
    <Card title="History" >
      {#snippet actions()}<Segmented bind:value={filter} options={[{ value: 'all', label: 'All' }, { value: 'failed', label: 'Failed' }, { value: 'scheduled', label: 'Scheduled' }, { value: 'mine', label: 'Mine' }]} label="Which builds" />{/snippet}
      {#if history.length}<RunTable runs={history.slice(0, many)} />{:else}<p class="muted">None.</p>{/if}
      <div class="c-between"><span class="muted c-small">Showing {Math.min(many, history.length)} of {history.length}</span>{#if history.length > many}<Button variant="ghost" size="sm" onclick={() => (many += 20)}>Show more</Button>{/if}</div>
    </Card>
  {/if}

  <div class="c-grid" style="--min: 400px">
    {#if lim}
      <Card title="Build limits" subtitle="Set on the server.">
        <dl class="c-facts">
          <div><dt>Memory per step</dt><dd>{mb(lim.memoryMB)}</dd></div>
          <div><dt>Processors per step</dt><dd>{lim.cpus}</dd></div>
          <div><dt>Builds at once</dt><dd>{lim.parallel}</dd></div>
          <div><dt>Time limit</dt><dd>{lim.minutes} min</dd></div>
          <div><dt>Steps as root</dt><dd>{lim.root ? 'Allowed' : 'Not allowed'}</dd></div>
        </dl>
        <p class="c-note ok"><ShieldCheck />Steps can't reach your apps, files or network.</p>
      </Card>
    {/if}
    <Card title="Build files">
      {#if lim}
        <dl class="c-facts">
          <div><dt>Cache per pipeline</dt><dd>up to {mb(lim.cacheMB)}</dd></div>
          <div><dt>Files per build</dt><dd>up to {mb(lim.artifactsMB)}</dd></div>
        </dl>
      {/if}
      <ul class="c-list">
        {#each kept.slice(0, 6) as r (r.id)}
          <li>
            <div class="c-item"><a href={gitHref({ repo: r.repo, tab: 'build', build: r.id })}>{plural(r.artifacts!.files, 'file')} from {r.repo}</a><span>“{r.subject}” · {fmtBytes(r.artifacts!.bytes, false, true)}{r.record ? ' · signed record' : ''}{r.release?.url ? ' · also on GitHub' : ''}</span></div>
            <Button size="sm" variant="ghost" label="Download" aria-label="Download the files {r.repo} kept at {r.commit.slice(0, 8)}" disabled={!mode.live} onclick={() => (location.href = artifactsUrl(r.id))}>{#snippet icon()}<Download />{/snippet}</Button>
          </li>
        {:else}<li class="muted">No files yet.</li>{/each}
      </ul>
    </Card>
  </div>
</div>

<RunBuild bind:open={picking} {repos} />

<style>
  .c-table a, .c-list a { color: inherit; text-decoration: none; } .c-table a:hover, .c-list a:hover { text-decoration: underline; }
  small { display: block; font-weight: 400; color: var(--text-muted); font-size: 0.834rem; margin-top: 2px; }
  .starts span { display: block; }
  .phone, .phone-in { display: none; }
  @media (max-width: 640px) {
    .phone { display: inline-flex; align-items: center; gap: 4px; float: right; margin-left: 8px; }
    .phone-in { display: inline; }
  }
  .ok > :global(svg) { color: var(--ok); }
</style>
