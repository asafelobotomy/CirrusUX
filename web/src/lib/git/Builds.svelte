<script lang="ts">
  // A repository's builds, newest first, followed while one runs.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import RunTable from './RunTable.svelte';
  import { listBuilds, type Repo } from './api';
  import { isOver, PIPELINE_FILE, type BuildRun } from './builds';
  import { gitData } from './state.svelte';

  let { repo }: { repo: Repo } = $props();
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
  <Card title="No builds yet" subtitle="Add {PIPELINE_FILE} to the repository to say what to run, push it, then press Run a build. For example:">
    <pre class="c-pre">steps:
  - name: test
    image: golang:1.25
    commands:
      - go vet ./...
      - go test ./...</pre>
  </Card>
{/if}
