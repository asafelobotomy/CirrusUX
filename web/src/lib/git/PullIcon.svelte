<script lang="ts">
  // A pull request's state as an icon, coloured like its badge.
  import type { PullState } from './pulls';
  import { GitMerge, GitPullRequest, GitPullRequestClosed } from '../icons';
  let { state, size = 16 }: { state: PullState; size?: number } = $props();
</script>

<span class="ic {state}" aria-hidden="true">{#if state === 'merged'}<GitMerge {size} />{:else if state === 'closed'}<GitPullRequestClosed {size} />{:else}<GitPullRequest {size} />{/if}</span>

<style>
  .ic { display: inline-flex; flex: none; }
  .open { color: var(--ok); }
  .merged { color: var(--accent); }
  .closed { color: var(--text-faint); }
</style>
