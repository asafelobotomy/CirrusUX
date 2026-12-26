<script lang="ts">
  // Branches or tags, newest first. The default branch can't be deleted;
  // tags can also be made here.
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
  import NewTagDialog from './NewTagDialog.svelte';
  import { GitBranch, Plus, Tag } from '../icons';

  let { repo, kind, mayChange, pulls = [] }: { repo: Repo; kind: 'branches' | 'tags'; mayChange: boolean; pulls?: Pull[] } = $props();
  let making = $state(false);

  const rows = $derived(
    kind === 'branches'
      ? repo.branches.map((b) => ({ name: b.name, commit: b.commit, time: b.time, note: b.subject }))
      : repo.tags.map((t) => ({ name: t.name, commit: t.commit, time: t.time, note: t.annotated ? [t.subject, t.tagger && `by ${t.tagger}`, t.signed && 'signed'].filter(Boolean).join(' · ') : '' })),
  );

  function del(name: string) {
    const req: ActionReq = kind === 'branches'
      ? { action: 'git_branch_delete', args: { name: repo.name, branch: name } }
      : { action: 'git_tag_delete', args: { name: repo.name, tag: name } };
    confirmGit(req, reload);
  }
</script>

{#if kind === 'tags' && mayChange && !repo.empty}
  <div class="c-between"><p class="muted">A tag is a name for one commit, such as a version.</p><Button variant="primary" onclick={() => (making = true)}>{#snippet icon()}<Plus />{/snippet}New tag</Button></div>
  <NewTagDialog bind:open={making} {repo} />
{/if}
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
      <li class="muted">{kind === 'branches' ? 'No branches yet.' : 'No tags yet. Make one here, or with git tag and a push.'}</li>
    {/each}
  </ul>
</Card>
{#if kind === 'branches' && repo.others?.length}
  <Card title="Other refs" subtitle="Made by a push, and neither branches nor tags. A clone doesn't fetch them, and nothing protects them. Delete one with git push origin :<its name>.">
    <ul class="c-list">
      {#each repo.others as o (o.name)}
        <li><div class="c-item"><code>{o.name}</code><span><code>{o.commit.slice(0, 8)}</code></span></div></li>
      {/each}
    </ul>
  </Card>
{/if}

<style>
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
  .ic { display: inline-flex; }
</style>
