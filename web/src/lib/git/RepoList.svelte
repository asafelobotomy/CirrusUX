<script lang="ts">
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import IconTile from '../components/IconTile.svelte';
  import Menu from '../components/Menu.svelte';
  import Bars from './Bars.svelte';
  import BuildBadge from './BuildBadge.svelte';
  import RepoQuick from './RepoQuick.svelte';
  import type { RepoSummary } from './api';
  import { activity } from './activity.svelte';
  import { lastBuild } from './allBuilds.svelte';
  import { confirmGit } from './actions';
  import { gitHref } from './diff';
  import { codeHref } from './codes';
  import { reload } from './state.svelte';
  import { has, mode } from '../api.svelte';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { fmtBytes } from '../format';
  import { GitBranch, GitCommit, Hammer, Settings, Trash2 } from '../icons';

  let { list, error }: { list: RepoSummary[] | null; error: string } = $props();
  const host = $derived(mode.setup === 'split' ? mode.gateway : mode.server);
  let quick = $state<string | null>(null);
  const weeks = (name: string) => activity.data?.repos.find((r) => r.name === name)?.weeks;
  const to = (name: string, tab: 'commits' | 'builds') => () => (location.hash = gitHref({ repo: name, tab }));
</script>

<Card title="Repositories" subtitle="Kept on {host}{mode.setup === 'split' ? `, so pushing works while ${mode.server} sleeps` : ''}. The gear opens a repository's settings without leaving this page.">
  {#if error}
    <p class="c-warn"><CodeText text={error} /></p>
  {:else if !list}
    <p class="muted">Loading…</p>
  {:else if list.length}
    <ul class="c-list">
      {#each list as r (r.name)}
        {@const b = lastBuild(r.name)}
        {@const w = weeks(r.name)}
        <li>
          <IconTile><GitBranch size={17} /></IconTile>
          <div class="c-item">
            <a class="name" href={gitHref({ repo: r.name, tab: 'files' })}>{r.name}</a>
            {#if r.description}<span>{r.description}</span>{/if}
          </div>
          <div class="c-end">
            {#if w && !r.empty}<Bars weeks={w} />{/if}
            {#if r.unreadable || (r.health && !r.health.ok)}<a class="plain" href={r.unreadable ? codeHref('CG-315') : gitHref({ repo: r.name, tab: 'settings' })} title={r.health?.problems?.join('\n') ?? 'git can\'t read this repository'}><Badge tone="bad">Damaged</Badge></a>{/if}
            {#if r.unreadable}{:else if r.empty}<Badge>Empty</Badge>{:else if b}<a class="plain" href={gitHref({ repo: r.name, tab: 'build', build: b.id })}><BuildBadge state={b.state} /></a>{/if}
            <span class="when muted c-small" title={r.lastCommit ? `${fmtDayTime(new Date(r.lastCommit))}, ${fmtBytes(r.size)}` : undefined}>{r.lastCommit ? fmtAgo(new Date(r.lastCommit)) : 'No commits'}</span>
            <button class="gear" aria-label="Settings for {r.name}" title="Settings for {r.name}" onclick={() => (quick = r.name)}><Settings size={17} /></button>
            <Menu label="More for {r.name}" items={[
              { label: 'Commits', icon: GitCommit, disabled: r.empty, run: to(r.name, 'commits') },
              ...(has('builds') || !mode.live ? [{ label: 'Builds', icon: Hammer, disabled: r.empty, run: to(r.name, 'builds') }] : []),
              { label: 'Delete…', icon: Trash2, danger: true, run: () => confirmGit({ action: 'git_delete', args: { name: r.name } }, reload) },
            ]} />
          </div>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="muted">No repositories yet. Make a new one, or bring one in from GitHub or anywhere else that speaks Git.</p>
  {/if}
</Card>

<RepoQuick bind:name={quick} />

<style>
  .name { font-family: var(--font-mono); color: inherit; text-decoration: none; font-size: 0.934rem; }
  .name:hover { text-decoration: underline; }
  .plain { text-decoration: none; }
  .when { min-width: 84px; text-align: right; }
  .gear { display: inline-grid; place-items: center; width: 32px; height: 32px; border: 0; border-radius: 8px; background: none; color: var(--text-muted); }
  .gear:hover { background: var(--hover); color: var(--text); }
  @media (max-width: 639px) { .when { min-width: 0; } .c-end { width: 100%; padding-left: 46px; } .when { margin-right: auto; text-align: left; } }
</style>
