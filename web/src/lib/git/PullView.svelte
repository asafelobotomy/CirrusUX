<script lang="ts">
  // One pull request: what it is for, where it stands, its commits and
  // its changes.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import CommitRows from './CommitRows.svelte';
  import FileDiffs from './FileDiffs.svelte';
  import Markdown from './Markdown.svelte';
  import MergeBox from './MergeBox.svelte';
  import PullBuilds from './PullBuilds.svelte';
  import PullNotes from './PullNotes.svelte';
  import PullEdit from './PullEdit.svelte';
  import PullIcon from './PullIcon.svelte';
  import { changePull, getPull, type Repo } from './api';
  import { isOver, type BuildRun } from './builds';
  import { gitHref, type GitRoute } from './diff';
  import { pipelineRuns, standing, STATE_TONE, STATE_WORD, type PullDetail } from './pulls';
  import { confirmGit } from './actions';
  import { gitData, reload } from './state.svelte';
  import { mode } from '../api.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { Pencil } from '../icons';

  let { repo, number, view, runs, mayChange }: { repo: Repo; number: number; view: GitRoute['view']; runs: BuildRun[]; mayChange: boolean } = $props();
  let p = $state.raw<PullDetail | null>(null);
  let error = $state('');
  let editing = $state(false);
  $effect(() => {
    void gitData.v;
    getPull(repo.name, number).then((v) => ((p = v), (error = '')), (e: Error) => ((p = null), (error = e.message)));
  });

  const here = (v?: GitRoute['view']) => gitHref({ repo: repo.name, tab: 'pull', pull: number, view: v });
  const headRuns = $derived(p ? pipelineRuns(runs, p.headSha) : []);
  // While it waits to merge or a build of it runs, the page keeps itself
  // up to date: the merge lands without anyone pressing anything.
  const busy = $derived(!!p && p.state === 'open' && (!!p.wait || headRuns.some((b) => !isOver(b.state))));
  $effect(() => {
    if (!busy || !mode.live) return;
    const t = setInterval(reload, 5000);
    return () => clearInterval(t);
  });
  const hasBranch = $derived(!!p && repo.branches.some((b) => b.name === p!.head));

  function setState(state: 'open' | 'closed') {
    if (!p) return;
    const closing = state === 'closed';
    ask({
      title: closing ? `Close pull request #${p.number} without merging?` : `Reopen pull request #${p.number}?`,
      body: closing
        ? `Nothing is merged and nothing is deleted: the branch ${p.head} stays as it is, and the pull request can be reopened.`
        : `It goes back to open and follows ${p.head} again.`,
      command: `${closing ? 'close' : 'reopen'}_pull_request repo=${repo.name} number=${p.number}`,
      confirmLabel: closing ? 'Close it' : 'Reopen',
      changelog: `${closing ? 'Closed' : 'Reopened'} pull request ${p.number} of ${repo.name}`,
      undo: closing ? 'Reopen it' : 'Close it again',
      run: () => {
        if (!mode.live) return toast(`${closing ? 'Closed' : 'Reopened'} (demo: nothing changed)`, 'info');
        changePull(repo.name, number, { state }).then(
          (v) => ((p = v), reload(), toast(`${closing ? 'Closed' : 'Reopened'} pull request #${v.number}. Written down in Activity.`, 'ok')),
          (e: Error) => toast(e.message, 'warn'),
        );
      },
    });
  }
</script>

{#if error}
  <p class="c-warn"><CodeText text={error} /></p>
  <div><Button onclick={() => (location.hash = gitHref({ repo: repo.name, tab: 'pulls' }))}>Back to the pull requests</Button></div>
{:else if !p}
  <p class="muted">Loading…</p>
{:else}
  <Card>
    <div class="c-between top">
      <h2 class="c-wrap">{p.title} <span class="faint num">#{p.number}</span></h2>
      {#if mayChange}
        <div class="c-end">
          <Button size="sm" onclick={() => (editing = true)}>{#snippet icon()}<Pencil />{/snippet}Edit</Button>
          {#if p.state === 'open'}<Button size="sm" onclick={() => setState('closed')}>Close…</Button>
          {:else if p.state === 'closed'}<Button size="sm" onclick={() => setState('open')}>Reopen…</Button>{/if}
        </div>
      {/if}
    </div>
    <p class="c-row meta">
      <Badge tone={STATE_TONE[p.state]}>{#snippet icon()}<PullIcon state={p!.state} size={14} />{/snippet}{STATE_WORD[p.state]}</Badge>
      <span class="muted c-wrap">
        {p.state === 'merged' ? 'Brought' : 'To bring'}
        {#if hasBranch}<a class="c-link" href={gitHref({ repo: repo.name, tab: 'files', ref: p.head })}><code>{p.head}</code></a>{:else}<code>{p.head}</code>{/if}
        into <a class="c-link" href={gitHref({ repo: repo.name, tab: 'files', ref: p.base })}><code>{p.base}</code></a>
        · <span title={fmtDayTime(new Date(p.opened))}>opened {fmtAgo(new Date(p.opened))}{p.author ? ` by ${p.author}` : ''}</span>
        {#if p.closed}· <span title={fmtDayTime(new Date(p.closed))}>{p.state} {fmtAgo(new Date(p.closed))}</span>{/if}
      </span>
    </p>
  </Card>

  <nav class="c-tabs" aria-label="Pull request {p.number}">
    <a href={here()} aria-current={!view ? 'page' : undefined}>Overview</a>
    <a href={here('commits')} aria-current={view === 'commits' ? 'page' : undefined}>Commits {p.changes.ahead}</a>
    <a href={here('changes')} aria-current={view === 'changes' ? 'page' : undefined}>Changes {p.changes.files.length}{p.changes.truncated ? '+' : ''}</a>
  </nav>

  {#if view === 'commits'}
    {#if p.changes.ahead > p.changes.commits.length}<p class="muted c-small">The newest {p.changes.commits.length} of {p.changes.ahead.toLocaleString('en-GB')} commits.</p>{/if}
    <Card>{#if p.changes.commits.length}<CommitRows repo={repo.name} commits={p.changes.commits} {runs} />{:else}<p class="muted">No commits.</p>{/if}</Card>
  {:else if view === 'changes'}
    <FileDiffs files={p.changes.files} truncated={p.changes.truncated} what="This pull request" />
  {:else}
    <Card title="What it is for">
      {#if p.body}<Markdown text={p.body} href={(path) => gitHref({ repo: repo.name, tab: 'files', ref: hasBranch ? p!.head : p!.base, path })} />
      {:else}<p class="muted">No description.{#if mayChange}{' '}<button type="button" class="c-link" onclick={() => (editing = true)}>Add one</button>{/if}</p>{/if}
    </Card>

    {#if p.state === 'open'}
      <Card title="Where it stands">
        <div class="c-stack">
          <p>{standing(p.changes, p.base, p.head)}</p>
          {#if headRuns.length}
            <PullBuilds repo={repo.name} runs={headRuns} of="the newest commit" />
          {:else}
            <p class="muted c-small">No build has run on its newest commit, <code>{p.headSha.slice(0, 8)}</code>.</p>
          {/if}
          <MergeBox repo={repo.name} pull={p} {runs} {mayChange} onmerged={reload} />
        </div>
      </Card>
    {/if}

    {#if p.state === 'merged' && mayChange && repo.branches.some((b) => b.name === p!.head && b.commit === p!.headSha) && p.head !== repo.defaultBranch}
      <Card title="The branch is still here">
        <div class="c-between">
          <p class="muted"><code>{p.head}</code> is merged. Deleting it can be undone from Activity for 30 days.</p>
          <Button onclick={() => confirmGit({ action: 'git_branch_delete', args: { name: repo.name, branch: p!.head } }, reload)}>Delete the branch…</Button>
        </div>
      </Card>
    {/if}

    <PullNotes repo={repo.name} pull={p} {mayChange} onchanged={(v) => (p = v)} />

    <Card title="History">
      <ul class="c-list">
        {#each [...(p.events ?? [])].reverse() as e, i (i)}
          <li><div class="c-item"><span>{e.text}</span><span title={fmtDayTime(new Date(e.at))}>{fmtAgo(new Date(e.at))}{e.who ? ` · ${e.who}` : ''}</span></div></li>
        {:else}
          <li class="muted">Nothing yet.</li>
        {/each}
      </ul>
    </Card>
  {/if}

  <PullEdit bind:open={editing} {repo} pull={p} onsaved={(v) => ((p = v), reload())} />
{/if}

<style>
  h2 { font-size: 1.334rem; font-weight: 700; letter-spacing: -0.01em; line-height: 1.25; }
  h2 .num { font-weight: 500; }
  .top { align-items: flex-start; }
  .meta { margin-top: 10px; }
  button.c-link { background: none; border: 0; padding: 0; cursor: pointer; }
</style>
