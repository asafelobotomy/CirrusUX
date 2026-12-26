<script lang="ts">
  // Opening a pull request: pick the two branches, see what would go
  // across, then give it a title and say why.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CommitRows from './CommitRows.svelte';
  import FileDiffs from './FileDiffs.svelte';
  import { compare, openPull, type Repo } from './api';
  import type { BuildRun } from './builds';
  import { gitHref } from './diff';
  import { MAX_TITLE, openFor, openProblem, standing, titleFrom, type Comparison, type Pull } from './pulls';
  import { reload } from './state.svelte';
  import { mode } from '../api.svelte';
  import { toast } from '../state/ui.svelte';

  let { repo, from, pulls, runs }: { repo: Repo; /** The branch the address names, if any. */ from: string; pulls: Pull[]; runs: BuildRun[] } = $props();

  const others = $derived(repo.branches.filter((b) => b.name !== repo.defaultBranch));
  // svelte-ignore state_referenced_locally
  let head = $state(repo.branches.some((b) => b.name === from) ? from : (others[0]?.name ?? ''));
  // svelte-ignore state_referenced_locally
  let base = $state(repo.defaultBranch);
  let title = $state('');
  let body = $state('');
  let touched = $state(false); // the title was typed, so it is left alone
  let busy = $state(false);
  let failed = $state('');

  let cmp = $state.raw<Comparison | null>(null);
  let cmpError = $state('');
  $effect(() => {
    const [b, h] = [base, head];
    cmp = null;
    cmpError = '';
    if (!b || !h || b === h) return;
    compare(repo.name, b, h).then(
      (c) => {
        if (b !== base || h !== head) return; // a later pick answered first
        cmp = c;
        if (!touched) title = titleFrom(h, c.commits);
      },
      (e: Error) => (cmpError = e.message),
    );
  });

  const twin = $derived(pulls.find((p) => p.state === 'open' && p.head === head && p.base === base) ?? null);
  const elsewhere = $derived(twin ? null : openFor(pulls, head));
  const problem = $derived(openProblem(title, body, base, head));
  const ready = $derived(!problem && !!cmp && cmp.ahead > 0 && !twin && !busy);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!ready) return;
    if (!mode.live) return toast('Pull request opened (demo: nothing changed)', 'info');
    busy = true;
    failed = '';
    try {
      const p = await openPull(repo.name, { title, body, base, head });
      reload();
      location.hash = gitHref({ repo: repo.name, tab: 'pull', pull: p.number });
    } catch (err) {
      failed = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<form class="c-stack" onsubmit={submit}>
  <Card title="New pull request" subtitle="Everything the first branch has that the second lacks would go across.">
    <div class="c-stack">
      <div class="c-row sides">
        <label class="c-field">Bring
          <select class="c-input mono" bind:value={head} aria-label="The branch to bring">
            {#each repo.branches as b (b.name)}<option value={b.name}>{b.name}</option>{/each}
          </select>
        </label>
        <label class="c-field">into
          <select class="c-input mono" bind:value={base} aria-label="The branch it goes into">
            {#each repo.branches as b (b.name)}<option value={b.name}>{b.name}</option>{/each}
          </select>
        </label>
      </div>
      {#if head === base}
        <p class="c-warn c-small">Pick two different branches.</p>
      {:else if cmpError}
        <p class="c-warn"><CodeText text={cmpError} /></p>
      {:else if !cmp}
        <p class="muted c-small">Comparing…</p>
      {:else}
        <p class="c-small" class:c-warn={cmp.ahead === 0} class:muted={cmp.ahead > 0}>{standing(cmp, base, head)}</p>
      {/if}
      {#if twin}
        <p class="c-warn c-small">These two branches already have an open pull request: <a class="c-link" href={gitHref({ repo: repo.name, tab: 'pull', pull: twin.number })}>#{twin.number} {twin.title}</a>.</p>
      {:else if elsewhere}
        <p class="muted c-small"><code>{head}</code> also has an open pull request into <code>{elsewhere.base}</code>: <a class="c-link" href={gitHref({ repo: repo.name, tab: 'pull', pull: elsewhere.number })}>#{elsewhere.number}</a>.</p>
      {/if}
      <label class="c-field">Title
        <input class="c-input" type="text" bind:value={title} oninput={() => (touched = true)} maxlength={MAX_TITLE} autocomplete="off" />
      </label>
      <label class="c-field">Description (optional)
        <textarea class="c-input" rows="6" bind:value={body} placeholder="What this changes and why. Markdown works."></textarea>
        <small>Kept with the pull request on this server. It isn't sent anywhere.</small>
      </label>
      {#if failed}<p class="c-warn"><CodeText text={failed} /></p>{/if}
      <div class="c-row end">
        {#if problem && cmp && cmp.ahead > 0 && !twin}<span class="muted c-small">{problem}</span>{/if}
        <Button type="button" onclick={() => (location.hash = gitHref({ repo: repo.name, tab: 'pulls' }))}>Cancel</Button>
        <Button variant="primary" type="submit" disabled={!ready}>{busy ? 'Opening…' : 'Open pull request'}</Button>
      </div>
    </div>
  </Card>
</form>

{#if cmp && cmp.ahead > 0}
  <h2 class="c-eyebrow">{cmp.ahead === 1 ? 'One commit' : `${cmp.ahead.toLocaleString('en-GB')} commits`}{cmp.ahead > cmp.commits.length ? `, the newest ${cmp.commits.length} shown` : ''}</h2>
  <Card><CommitRows repo={repo.name} commits={cmp.commits} {runs} /></Card>
  <FileDiffs files={cmp.files} truncated={cmp.truncated} what="This branch" />
{/if}

<style>
  .sides { align-items: flex-end; }
  .sides select { min-width: 180px; }
  textarea { resize: vertical; min-height: 96px; line-height: 1.5; }
  .end { justify-content: flex-end; }
</style>
