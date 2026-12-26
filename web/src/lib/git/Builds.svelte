<script lang="ts">
  // A repository's builds, newest first, followed while one runs.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import RunTable from './RunTable.svelte';
  import { getStarter, listBuilds, type Repo } from './api';
  import { isOver, PIPELINE_FILE, type BuildRun } from './builds';
  import { gitData } from './state.svelte';

  let { repo }: { repo: Repo } = $props();
  const KINDS: Record<string, string> = { go: 'Go', node: 'Node.js', python: 'Python', rust: 'Rust' };
  let list = $state<BuildRun[] | null>(null);
  let error = $state('');
  async function load() {
    try {
      list = await listBuilds(repo.name);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => {
    void gitData.v;
    void load();
  });
  const starter = $derived(list && !list.length && !repo.empty ? getStarter(repo.name) : null);
  // While a build is waiting or running, follow it.
  $effect(() => {
    if (!list?.some((b) => !isOver(b.state))) return;
    const t = setTimeout(load, 3000);
    return () => clearTimeout(t);
  });

</script>

{#if error}
  <p class="c-warn"><CodeText text={error} /></p>
{:else if !list}
  <p class="muted">Loading…</p>
{:else if list.length}
  <Card><RunTable runs={list} repo={false} /></Card>
{:else}
  <Card title="No builds yet" subtitle={repo.empty ? 'Push something to it first.' : `Add ${PIPELINE_FILE} to the repository to say what to run, push it, then press Run a build.`}>
    {#await starter then s}
      {#if s}
        <p class="muted c-small">{KINDS[s.kind] ? `It looks like a ${KINDS[s.kind]} project, so this is a start. Change it to fit.` : 'For example:'}</p>
        <CodeLine wrap label="Copy the pipeline" text={s.text} />
      {/if}
    {:catch}<p class="muted">docs/BUILDS.md has examples.</p>{/await}
  </Card>
{/if}
