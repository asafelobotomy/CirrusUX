<script lang="ts">
  // One repository: its heading, the tabs, and whatever tab is open.
  import CodeText from './CodeText.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import PageHead from '../components/PageHead.svelte';
  import CloneNote from './CloneNote.svelte';
  import Files from './Files.svelte';
  import Commits from './Commits.svelte';
  import CommitView from './CommitView.svelte';
  import Refs from './Refs.svelte';
  import Releases from './Releases.svelte';
  import RepoSettings from './RepoSettings.svelte';
  import RunBuild from './RunBuild.svelte';
  import Builds from './Builds.svelte';
  import BuildView from './BuildView.svelte';
  import Pulls from './Pulls.svelte';
  import PullView from './PullView.svelte';
  import NewPull from './NewPull.svelte';
  import type { Pull } from './pulls';
  import Todos from './Todos.svelte';
  import { getRepo, listBuilds, listPulls, type Repo } from './api';
  import type { BuildRun } from './builds';
  import { gitHref, remoteName, type GitRoute, type GitTab } from './diff';
  import { gitData } from './state.svelte';
  import { codeHref } from './codes';
  import { has, mode } from '../api.svelte';
  import { useCrumbs } from '../shell/crumbs.svelte';
  import { fmtAgo } from '../time.svelte';
  import { Play } from '../icons';

  let { route }: { route: GitRoute } = $props();
  let r = $state.raw<Repo | null>(null);
  let error = $state('');
  let runs = $state.raw<BuildRun[]>([]);
  let running = $state(false);
  // Builds show when the server can run them (docs/BUILDS.md), and in demo mode.
  const builds = $derived(has('builds') || !mode.live);
  $effect(() => {
    void gitData.v;
    getRepo(route.repo!).then((v) => ((r = v), (error = '')), (e: Error) => (error = e.message));
    if (builds) listBuilds(route.repo!).then((l) => (runs = l), () => {});
    listPulls(route.repo!).then((l) => ((pulls = l), (pullsError = '')), (e: Error) => (pullsError = e.message));
  });
  let pulls = $state.raw<Pull[] | null>(null);
  let pullsError = $state('');
  const openPulls = $derived(pulls?.filter((p) => p.state === 'open').length ?? 0);

  const TABS = $derived<{ tab: GitTab; label: string }[]>([
    { tab: 'files', label: 'Files' },
    { tab: 'commits', label: 'Commits' },
    { tab: 'pulls', label: openPulls ? `Pull requests ${openPulls}` : 'Pull requests' },
    { tab: 'todo', label: 'To do' },
    ...(builds ? [{ tab: 'builds' as GitTab, label: 'Builds' }] : []),
    { tab: 'branches', label: 'Branches' },
    { tab: 'tags', label: 'Tags' },
    { tab: 'releases', label: 'Releases' },
    { tab: 'settings', label: 'Settings' },
  ]);
  const active = $derived(route.tab === 'commit' ? 'commits' : route.tab === 'build' ? 'builds' : route.tab === 'pull' || route.tab === 'pull-new' ? 'pulls' : route.tab);
  useCrumbs(() => [
    { label: route.repo!, href: gitHref({ repo: route.repo, tab: 'files' }) },
    ...(route.tab === 'files' ? [] : [{ label: active === 'pulls' ? 'Pull requests' : (TABS.find((t) => t.tab === active)?.label ?? ''), href: gitHref({ repo: route.repo, tab: active }) }]),
    ...(route.tab === 'commit' ? [{ label: route.sha!.slice(0, 8) }] : route.tab === 'build' ? [{ label: runs.find((b) => b.id === route.build)?.subject || 'Build' }]
      : route.tab === 'pull' ? [{ label: `#${route.pull}` }] : route.tab === 'pull-new' ? [{ label: 'New' }] : []),
  ]);

  const ref = $derived(route.ref ?? r?.defaultBranch ?? '');
  const change = $derived(r?.mayChange !== false);
  const last = $derived(runs.find((b) => b.state === 'failed' || b.state === 'passed'));
</script>

{#if error && !r}
  <div class="c-page">
    <PageHead title="Couldn't open this repository"><CodeText text={error} /></PageHead>
    <div><Button onclick={() => (location.hash = '#/git')}>All repositories</Button></div>
  </div>
{:else if !r}
  <p class="muted">Loading…</p>
{:else if route.tab === 'build' && route.build}
  <BuildView repo={r.name} id={route.build} mayChange={change} />
{:else}
  <div class="c-page">
    {#if route.tab === 'settings'}
      <PageHead title="{r.name} settings" lede={change ? undefined : "Your account can't change this repository."} />
    {:else}
      <PageHead title={r.name}>
        {r.description ? r.description.replace(/([^.!?])$/, '$1.') + ' ' : ''}{#if last}The last build on <code>{last.ref}</code> {last.state} {fmtAgo(new Date(last.created))}.{:else if r.empty}Nothing pushed yet.{/if}
        {#snippet actions()}
          {#if builds && change && !r!.empty}<Button variant={active === 'builds' ? 'primary' : 'secondary'} onclick={() => (running = true)}>{#snippet icon()}<Play />{/snippet}Run build…</Button>{/if}
        {/snippet}
      </PageHead>
    {/if}

    <nav class="c-tabs" aria-label="{r.name} sections">
      {#each TABS as t (t.tab)}
        <a href={gitHref({ repo: r.name, tab: t.tab, ...(t.tab === 'files' || t.tab === 'commits' ? { ref: route.ref } : {}) })} aria-current={active === t.tab ? 'page' : undefined}>{t.label}</a>
      {/each}
    </nav>

    {#if r.unreadable && active !== 'settings'}
      <Card title="Git can't read this repository" subtitle="Its files on the disk are damaged or missing.">
        <p><a class="c-link" href={gitHref({ repo: r.name, tab: 'settings' })}>Settings</a> lists what the health check found. <a class="c-link" href={codeHref('CG-315')}>CG-315</a> says how to get the repository back.</p>
      </Card>
    {:else if r.empty && (active === 'files' || active === 'commits')}
      <Card title="Empty repository" subtitle="Push a project from your computer:">
        <CodeLine wrap label="Copy commands" text={`cd my-project\ngit remote add ${remoteName(mode.server)} ${r.cloneUrl}\ngit push ${remoteName(mode.server)} main`} />
        <p class="muted c-small">Or start fresh:</p>
        <CodeLine text={`git clone ${r.cloneUrl}`} label="Copy clone command" />
        <CloneNote repo={r} />
      </Card>
    {:else if route.tab === 'files'}
      <Files repo={r} {ref} path={route.path ?? ''} {runs} />
    {:else if route.tab === 'commits'}
      {#key ref}<Commits repo={r} {ref} {runs} />{/key}
    {:else if route.tab === 'commit' && route.sha}
      <CommitView repo={r.name} sha={route.sha} {runs} branches={r.branches.map((b) => b.name)} defaultBranch={r.defaultBranch} mayChange={change} rules={r.links ?? []} />
    {:else if route.tab === 'pulls'}
      <Pulls repo={r} {pulls} error={pullsError} mayChange={change} />
    {:else if route.tab === 'pull-new'}
      {#key route.ref}<NewPull repo={r} from={route.ref ?? ''} pulls={pulls ?? []} {runs} />{/key}
    {:else if route.tab === 'pull' && route.pull}
      {#key route.pull}<PullView repo={r} number={route.pull} view={route.view} {runs} mayChange={change} />{/key}
    {:else if route.tab === 'todo'}
      <Todos repo={r.name} mayChange={change} rules={r.links ?? []} />
    {:else if route.tab === 'builds'}
      <Builds repo={r} />
    {:else if route.tab === 'branches' || route.tab === 'tags'}
      <Refs repo={r} kind={route.tab} mayChange={change} pulls={pulls ?? []} />
    {:else if route.tab === 'releases'}
      <Releases repo={r} mayChange={change} />
    {:else if route.tab === 'settings'}
      <RepoSettings repo={r} mayChange={change} />
    {/if}
  </div>
{/if}

{#if r && builds}<RunBuild bind:open={running} repos={[r.name]} repo={r.name} />{/if}
