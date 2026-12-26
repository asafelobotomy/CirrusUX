<script lang="ts">
  // Whether an open pull request can be merged, the ways to do it, and
  // what to do when its two branches clash.
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Segmented from '../components/Segmented.svelte';
  import { confirmGit } from './actions';
  import PullBuilds from './PullBuilds.svelte';
  import type { BuildRun } from './builds';
  import { MERGE_WAYS, buildsStand, buildsWarning, mergeBlock, mergeCommands, mergeHow, mergeWays, pipelineRuns, settleCommands, type MergeMethod, type PullDetail } from './pulls';
  import { mode } from '../api.svelte';
  import { Clock, GitMerge } from '../icons';

  let { repo, pull, runs, mayChange, onmerged }: { repo: string; pull: PullDetail; runs: BuildRun[]; mayChange: boolean; onmerged: () => void } = $props();
  const check = $derived(pull.merge ?? { clean: false, forward: false, clashes: [] });
  const ways = $derived(mergeWays(check));
  const block = $derived(pull.merge ? mergeBlock(check, pull.base, pull.head) : '');
  let picked = $state<MergeMethod>('merge');
  const method = $derived(ways.includes(picked) ? picked : ways[0]);

  const args = $derived({ name: repo, number: String(pull.number) });
  const merge = () => confirmGit({ action: 'git_pull_merge', args: { ...args, method: method! } }, onmerged);
  const wait = () => confirmGit({ action: 'git_pull_wait', args: { ...args, method: method! } }, onmerged);
  const unwait = () => confirmGit({ action: 'git_pull_unwait', args }, onmerged);
  // While it waits, the builds that count are those of what would land.
  const waitRuns = $derived(pull.wait ? pipelineRuns(runs, pull.wait.sha) : []);
  const warning = $derived(buildsWarning(buildsStand(pipelineRuns(runs, pull.headSha)), pull.head));
</script>

{#if !pull.merge}
  <!-- An older gateway, or the demo: merged on a computer. -->
{:else if pull.wait}
  <div class="c-tight">
    <p><strong>Set to merge {mergeHow(pull.wait.method)} once its builds pass.</strong></p>
    <p class="muted c-small">What would land on <code>{pull.base}</code> is commit <code>{pull.wait.sha.slice(0, 8)}</code>. When every build of it passes, <code>{pull.base}</code> moves to exactly that commit. If one fails, nothing moves. A push to either branch starts the builds over.</p>
    {#if waitRuns.length}<PullBuilds {repo} runs={waitRuns} of="the merged result" />{/if}
    {#if mayChange}<div class="c-row"><Button onclick={unwait}>Stop waiting…</Button></div>{/if}
  </div>
{:else if ways.length && method}
  <div class="c-tight">
    <p class="ok"><strong>{check.forward ? `${pull.base} has nothing new, so this merges without a join.` : 'The two branches merge cleanly.'}</strong></p>
    {#if mayChange}
      {#if pull.mustWait}<p class="muted c-small"><code>{pull.base}</code> only takes commits that passed their builds, so the merged result is built first.</p>
      {:else if warning}<p class="c-warn c-small">{warning}</p>{/if}
      <div class="c-row">
        {#if ways.length > 1}<Segmented bind:value={picked} label="How to merge" options={MERGE_WAYS.filter((w) => ways.includes(w.value))} />{/if}
        {#if !pull.mustWait}<Button variant="primary" onclick={merge}>{#snippet icon()}<GitMerge />{/snippet}Merge…</Button>{/if}
        {#if pull.canWait}<Button variant={pull.mustWait ? 'primary' : undefined} onclick={wait}>{#snippet icon()}<Clock />{/snippet}Merge when builds pass…</Button>{/if}
      </div>
      <p class="muted c-small">{MERGE_WAYS.find((w) => w.value === method)?.lands} It lands on <code>{pull.base}</code>{method === 'forward' ? '' : ', made in the name on your Git profile'}.{#if check.oldGit} git on the gateway is older than 2.38, so the other ways aren't on offer.{/if}</p>
    {:else}
      <p class="muted c-small">Your account can read this repository, not merge into it.</p>
    {/if}
  </div>
{:else}
  <div class="c-tight">
    <p class="c-warn"><strong>It can't be merged here yet.</strong> {block}</p>
    {#if check.clashes.length}
      <ul class="files mono c-small">{#each check.clashes.slice(0, 20) as f (f)}<li>{f}</li>{/each}{#if check.clashes.length > 20}<li class="muted">and {check.clashes.length - 20} more</li>{/if}</ul>
      <p class="muted c-small">Settle it on your computer and push. This page then offers the merge.</p>
      <CodeLine wrap label="Copy the commands" text={settleCommands(pull, mode.server)} />
    {/if}
  </div>
{/if}

<details class="c-small">
  <summary class="muted">{pull.merge ? 'Or merge on your computer' : 'To merge it, run these on your computer'}</summary>
  <div class="c-tight inner">
    <p class="muted">Once <code>{pull.base}</code> holds these commits here, this pull request is marked merged by itself.</p>
    <CodeLine wrap label="Copy the commands" text={mergeCommands(pull, mode.server)} />
  </div>
</details>

<style>
  .ok { color: var(--ok); }
  .files { margin: 0; padding-left: 1.2em; display: flex; flex-direction: column; gap: 2px; overflow-wrap: anywhere; }
  summary { cursor: pointer; }
  .inner { margin-top: 8px; }
</style>
