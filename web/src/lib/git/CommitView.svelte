<script lang="ts">
  // One commit: its message and, per file, a unified diff.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import FileDiffs from './FileDiffs.svelte';
  import BuildBadge from './BuildBadge.svelte';
  import type { BuildRun } from './builds';
  import { commitRun } from './results';
  import { getCommit } from './api';
  import { gitHref } from './diff';
  import Button from '../components/Button.svelte';
  import { confirmGit } from './actions';
  import { reload } from './state.svelte';
  import { fmtDayTime } from '../time.svelte';

  let { repo, sha, runs, branches = [], defaultBranch = '', mayChange = false }: { repo: string; sha: string; runs: BuildRun[]; branches?: string[]; defaultBranch?: string; mayChange?: boolean } = $props();
  let on = $state('');
  const revert = (full: string) => confirmGit({ action: 'git_revert', args: { name: repo, branch: on || defaultBranch, sha: full } }, reload);
  const detail = $derived(getCommit(repo, sha));
  const run = $derived(commitRun(runs, sha));
</script>

{#await detail}
  <p class="muted">Loading…</p>
{:then d}
  {@const [subject, ...rest] = d.message.split('\n')}
  <Card>
    <div class="c-between"><h2>{subject}</h2>{#if run}<a href={gitHref({ repo, tab: 'build', build: run.id })}><BuildBadge state={run.state} /></a>{/if}</div>
    {#if rest.join('\n').trim()}<pre class="msg">{rest.join('\n').trim()}</pre>{/if}
    <p class="muted c-small c-wrap">{d.author} ({d.email}) · {fmtDayTime(new Date(d.time))} · <code>{d.sha.slice(0, 12)}</code>{#each d.parents as p (p)}{' · after '}<a class="c-link" href={gitHref({ repo, tab: 'commit', sha: p })}><code>{p.slice(0, 8)}</code></a>{/each}</p>
  </Card>
  {#if mayChange && d.parents.length === 1 && branches.length}
    <div class="c-row revert">
      <label class="c-field">Revert on<select class="c-input" bind:value={on}><option value="">{defaultBranch}</option>{#each branches.filter((b) => b !== defaultBranch) as b (b)}<option value={b}>{b}</option>{/each}</select></label>
      <Button onclick={() => revert(d.sha)}>Revert…</Button>
    </div>
  {/if}
  <FileDiffs files={d.files} truncated={d.truncated} what="This commit" />
{:catch e}
  <p class="c-warn"><CodeText text={e.message} /></p>
{/await}

<style>
  .revert { align-items: flex-end; }
  .c-between h2 { font-size: 1.15rem; overflow-wrap: anywhere; }
  .msg { white-space: pre-wrap; font-family: inherit; margin: 0; line-height: 1.55; }
</style>
