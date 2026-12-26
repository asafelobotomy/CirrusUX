<script lang="ts">
  // Branches or tags, newest first. The default branch can't be deleted.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import { type Repo } from './api';
  import { confirmGit } from './actions';
  import type { ActionReq } from '../state/actions';
  import { gitHref } from './diff';
  import { openFor, type Pull } from './pulls';
  import { reload } from './state.svelte';
  import { fmtAgo } from '../time.svelte';
  import { GitBranch, Tag } from '../icons';

  let { repo, kind, mayChange, pulls = [] }: { repo: Repo; kind: 'branches' | 'tags'; mayChange: boolean; pulls?: Pull[] } = $props();

  const rows = $derived(
    kind === 'branches'
      ? repo.branches.map((b) => ({ name: b.name, commit: b.commit, time: b.time, note: b.subject }))
      : repo.tags.map((t) => ({ name: t.name, commit: t.commit, time: t.time, note: '' })),
  );

  function del(name: string) {
    const req: ActionReq = kind === 'branches'
      ? { action: 'git_branch_delete', args: { name: repo.name, branch: name } }
      : { action: 'git_tag_delete', args: { name: repo.name, tag: name } };
    confirmGit(req, reload);
  }
</script>

<Card>
  <ul class="c-list">
    {#each rows as r (r.name)}
      <li>
        <span class="muted ic">{#if kind === 'branches'}<GitBranch size={16} />{:else}<Tag size={16} />{/if}</span>
        <div class="c-item"><a href={gitHref({ repo: repo.name, tab: 'files', ref: r.name })}><code>{r.name}</code></a><span>{r.note ? `${r.note} · ` : ''}{fmtAgo(new Date(r.time))} · <code>{r.commit.slice(0, 8)}</code></span></div>
        {#if kind === 'branches' && r.name === repo.defaultBranch}<Badge tone="accent">Default</Badge>
        {:else}
          {#if kind === 'branches'}
            {@const pull = openFor(pulls, r.name)}
            {#if pull}<a class="c-link c-small" href={gitHref({ repo: repo.name, tab: 'pull', pull: pull.number })}>Pull request #{pull.number}</a>
            {:else if mayChange}<Button size="sm" variant="ghost" onclick={() => (location.hash = gitHref({ repo: repo.name, tab: 'pull-new', ref: r.name }))}>Open a pull request</Button>{/if}
          {/if}
          {#if mayChange}<Button size="sm" variant="ghost" aria-label="Delete {r.name}" onclick={() => del(r.name)}>Delete…</Button>{/if}
        {/if}
      </li>
    {:else}
      <li class="muted">{kind === 'branches' ? 'No branches yet.' : 'No tags yet. Make one with git tag, then push it.'}</li>
    {/each}
  </ul>
</Card>

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
  .ic { display: inline-flex; }
</style>
