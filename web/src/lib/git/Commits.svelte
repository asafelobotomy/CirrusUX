<script lang="ts">
  // The commits on a branch or tag, by day.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import BuildBadge from './BuildBadge.svelte';
  import RefPicker from './RefPicker.svelte';
  import { getCommits, type Commit, type Repo } from './api';
  import type { BuildRun } from './builds';
  import { commitRun } from './results';
  import { gitHref } from './diff';
  import { fmtAgo, fmtDay, fmtDayTime, localMidnight } from '../time.svelte';
  import { GitCommit } from '../icons';

  let { repo, ref, runs }: { repo: Repo; ref: string; runs: BuildRun[] } = $props();
  let page = $state(1);
  const commits = $derived(getCommits(repo.name, ref, '', page));

  function days(list: Commit[]): { day: number; list: Commit[] }[] {
    const out: { day: number; list: Commit[] }[] = [];
    for (const c of list) {
      const day = localMidnight(new Date(c.time)).getTime();
      if (out.at(-1)?.day === day) out.at(-1)!.list.push(c);
      else out.push({ day, list: [c] });
    }
    return out;
  }
</script>

<RefPicker {repo} {ref} tab="commits" />
{#await commits}
  <p class="muted">Loading…</p>
{:then list}
  {#each days(list) as d}
    <section class="c-tight">
      <h2 class="c-eyebrow">{fmtDay(new Date(d.day))}</h2>
      <Card>
        <ul class="c-list">
          {#each d.list as c (c.sha)}
            {@const run = commitRun(runs, c.sha)}
            <li>
              <span class="muted ic"><GitCommit size={16} /></span>
              <div class="c-item"><a href={gitHref({ repo: repo.name, tab: 'commit', sha: c.sha })}>{c.subject}</a><span title={fmtDayTime(new Date(c.time))}>{c.author} · {fmtAgo(new Date(c.time))}</span></div>
              <div class="c-end">{#if run}<a href={gitHref({ repo: repo.name, tab: 'build', build: run.id })}><BuildBadge state={run.state} /></a>{/if}<code class="faint">{c.sha.slice(0, 8)}</code></div>
            </li>
          {/each}
        </ul>
      </Card>
    </section>
  {:else}
    <Card><p class="muted">No commits here.</p></Card>
  {/each}
  {#if page > 1 || list.length === 50}
    <div class="c-row"><Button disabled={page === 1} onclick={() => page--}>Newer</Button><Button disabled={list.length < 50} onclick={() => page++}>Older</Button></div>
  {/if}
{:catch e}
  <p class="c-warn"><CodeText text={e.message} /></p>
{/await}

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
  .ic { display: inline-flex; }
</style>
