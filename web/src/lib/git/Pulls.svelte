<script lang="ts">
  // A repository's pull requests: open first, then merged and closed.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Segmented from '../components/Segmented.svelte';
  import PullIcon from './PullIcon.svelte';
  import type { Repo } from './api';
  import { gitHref } from './diff';
  import { pullCounts, type Pull, type PullState } from './pulls';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { Plus } from '../icons';

  let { repo, pulls, error, mayChange }: { repo: Repo; pulls: Pull[] | null; error: string; mayChange: boolean } = $props();
  let show = $state<PullState>('open');
  const counts = $derived(pullCounts(pulls ?? []));
  const rows = $derived((pulls ?? []).filter((p) => p.state === show));
  // A repository with one branch has nothing to bring anywhere yet.
  const canOpen = $derived(mayChange && repo.branches.length > 1);
  const when = (p: Pull) => (p.state === 'open' ? `opened ${fmtAgo(new Date(p.opened))}` : `${p.state} ${fmtAgo(new Date(p.closed ?? p.updated))}`);
  const EMPTY: Record<PullState, string> = { open: 'No open pull requests.', merged: 'Nothing has been merged through a pull request yet.', closed: 'No pull requests were closed without merging.' };
</script>

<div class="c-between">
  <Segmented bind:value={show} label="Which pull requests" options={[
    { value: 'open', label: `Open ${counts.open}` }, { value: 'merged', label: `Merged ${counts.merged}` }, { value: 'closed', label: `Closed ${counts.closed}` },
  ]} />
  {#if canOpen}<Button variant="primary" onclick={() => (location.hash = gitHref({ repo: repo.name, tab: 'pull-new' }))}>{#snippet icon()}<Plus />{/snippet}New pull request</Button>{/if}
</div>

{#if error}
  <p class="c-warn"><CodeText text={error} /></p>
{:else if !pulls}
  <p class="muted">Loading…</p>
{:else if pulls.length === 0}
  <Card title="No pull requests yet" subtitle="A pull request shows everything a branch would change before it goes into {repo.defaultBranch}.">
    <p class="muted">{#if repo.branches.length > 1}Pick a branch, look over its commits and changes, and give it a title.{:else}Push a second branch first: this repository has only <code>{repo.defaultBranch}</code>.{/if}</p>
  </Card>
{:else}
  <Card>
    <ul class="c-list">
      {#each rows as p (p.number)}
        <li>
          <PullIcon state={p.state} />
          <div class="c-item">
            <a href={gitHref({ repo: repo.name, tab: 'pull', pull: p.number })}>{p.title}</a>
            <span title={fmtDayTime(new Date(p.opened))}>#{p.number} · <code>{p.head}</code> into <code>{p.base}</code> · {when(p)}{p.author ? ` · ${p.author}` : ''}</span>
          </div>
        </li>
      {:else}
        <li class="muted">{EMPTY[show]}</li>
      {/each}
    </ul>
  </Card>
{/if}

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
</style>
