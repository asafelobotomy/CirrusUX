<script lang="ts">
  // A repository's builds, newest first, followed while one runs.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import RunTable from './RunTable.svelte';
  import { getStarter, listBuilds, type Repo } from './api';
  import { isOver, PIPELINE_FILE, pipelineFile, type BuildRun } from './builds';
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
  {#await starter}
    <Card title="No builds yet" />
  {:then s}
    {#if s?.pipelines?.length}
      <Card title="No builds yet" subtitle="Press Run build.">
        <p class="muted c-small">{repo.defaultBranch} has {s.pipelines.map(pipelineFile).join(', ')}.</p>
      </Card>
    {:else}
      <Card title="No builds yet" subtitle={repo.empty ? 'Push something first.' : `Add ${PIPELINE_FILE} to say what to run, push it, then press Run build.`}>
        {#if s?.text}
          <p class="muted c-small">{KINDS[s.kind] ? `A start for a ${KINDS[s.kind]} project:` : 'For example:'}</p>
          <CodeLine wrap label="Copy pipeline" text={s.text} />
        {/if}
      </Card>
    {/if}
  {:catch}
    <Card title="No builds yet" subtitle={`Add ${PIPELINE_FILE} to say what to run, push it, then press Run build.`}><p class="muted">Examples: docs/BUILDS.md.</p></Card>
  {/await}
{/if}
