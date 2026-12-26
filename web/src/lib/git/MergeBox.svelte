<script lang="ts">
  // Whether an open pull request can be merged, the ways to do it, and
  // what to do when its two branches clash.
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Segmented from '../components/Segmented.svelte';
  import { confirmGit } from './actions';
  import { MERGE_WAYS, mergeBlock, mergeCommands, mergeWays, settleCommands, type MergeMethod, type PullDetail } from './pulls';
  import { mode } from '../api.svelte';
  import { GitMerge } from '../icons';

  let { repo, pull, mayChange, onmerged }: { repo: string; pull: PullDetail; mayChange: boolean; onmerged: () => void } = $props();
  const check = $derived(pull.merge ?? { clean: false, forward: false, clashes: [] });
  const ways = $derived(mergeWays(check));
  const block = $derived(pull.merge ? mergeBlock(check, pull.base, pull.head) : '');
  let picked = $state<MergeMethod>('merge');
  const method = $derived(ways.includes(picked) ? picked : ways[0]);

  const merge = () => confirmGit({ action: 'git_pull_merge', args: { name: repo, number: String(pull.number), method } }, onmerged);
</script>

{#if !pull.merge}
  <!-- An older gateway, or the demo: merged on a computer. -->
{:else if ways.length && method}
  <div class="c-tight">
    <p class="ok"><strong>{check.forward ? `${pull.base} has nothing new, so this merges without a join.` : 'The two branches merge cleanly.'}</strong></p>
    {#if mayChange}
      <div class="c-row">
        {#if ways.length > 1}<Segmented bind:value={picked} label="How to merge" options={MERGE_WAYS.filter((w) => ways.includes(w.value))} />{/if}
        <Button variant="primary" onclick={merge}>{#snippet icon()}<GitMerge />{/snippet}Merge…</Button>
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
