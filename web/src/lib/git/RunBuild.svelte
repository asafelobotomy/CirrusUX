<script lang="ts">
  // Which repository, branch and pipeline to build.
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import { getRepo, getTree, type Repo } from './api';
  import { PIPELINE_FILE, pipelineFile, pipelineNames } from './builds';
  import { confirmRun } from './run';
  let { open = $bindable(false), repos, repo: fixed }: { open?: boolean; repos: string[]; repo?: string } = $props();
  let name = $state('');
  let info = $state<Repo | null>(null);
  let ref = $state('');
  let pipelines = $state<string[] | null>(null);
  let pipeline = $state('build');

  $effect(() => {
    if (open && !name) name = fixed ?? repos[0] ?? '';
  });
  $effect(() => {
    if (!open || !name) return;
    const want = name;
    info = null; ref = '';
    getRepo(want).then((r) => { if (want === name) { info = r; ref = r.defaultBranch; } }, () => {});
  });
  $effect(() => {
    const [want, at] = [name, ref];
    pipelines = null;
    if (!open || !want || !at || info?.empty) return;
    getTree(want, at, '.cirrus').then((t) => pipelineNames(t.entries), () => [] as string[]).then((names) => {
      if (want !== name || at !== ref) return;
      pipelines = names;
      if (!names.includes(pipeline)) pipeline = names[0] ?? 'build';
    });
  });
  function submit(e: SubmitEvent): void {
    e.preventDefault();
    open = false;
    confirmRun(name, ref, pipeline);
  }
</script>

<Dialog bind:open label="Run a build">
  <form class="c-stack" onsubmit={submit}>
    <h2>Run a build</h2>
    {#if !fixed}
      <label class="c-field">Repository<select class="c-input" bind:value={name}>{#each repos as r (r)}<option>{r}</option>{/each}</select></label>
    {/if}
    {#if info?.empty}
      <p class="muted">Nothing has been pushed to {name} yet.</p>
    {:else}
      <label class="c-field">Branch or tag
        <select class="c-input" bind:value={ref} disabled={!info}>
          {#each info?.branches ?? [] as b (b.name)}<option>{b.name}</option>{/each}
          {#each info?.tags ?? [] as t (t.name)}<option>{t.name}</option>{/each}
        </select>
      </label>
      <label class="c-field">Pipeline
        <select class="c-input" bind:value={pipeline} disabled={!pipelines?.length}>{#each pipelines ?? [] as p (p)}<option value={p}>{pipelineFile(p)}</option>{/each}</select>
        {#if pipelines && !pipelines.length}<small>There's no {PIPELINE_FILE} on {ref} yet. It says what to run; docs/BUILDS.md has examples.</small>{/if}
      </label>
    {/if}
    <div class="end"><Button type="button" onclick={() => (open = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!ref || !pipelines?.length}>Run it…</Button></div>
  </form>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  .c-field select { width: 100%; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
