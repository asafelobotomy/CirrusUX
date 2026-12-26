<script lang="ts">
  // Builds under way and in line, with where each one has got to.
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import StepBars from './StepBars.svelte';
  import { allBuilds, loadAllBuilds } from './allBuilds.svelte';
  import { fmtBuildTime, isOver, startedBy, took, typical, type BuildRun } from './builds';
  import { gitHref } from './diff';
  import { countWords } from './people';
  import { confirmCancel } from './run';
  import { confirmWake } from '../state/actions';
  import { live } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo, now } from '../time.svelte';
  import { Eye, Loader, Moon, Square, Sun } from '../icons';

  const running = $derived(allBuilds.runs.filter((r) => r.state === 'running'));
  const waiting = $derived(allBuilds.runs.filter((r) => r.state === 'queued').reverse());
  const atOnce = $derived(live.buildLimits?.parallel ?? 0);
  const usual = (r: BuildRun) => typical(allBuilds.runs.filter((x) => x.repo === r.repo && (x.file ?? 'build') === (r.file ?? 'build')));
  function progress(r: BuildRun): string {
    const i = r.steps.findIndex((s) => !isOver(s.state));
    const t = usual(r);
    return `${i >= 0 ? `Step ${i + 1} of ${r.steps.length}, ${r.steps[i].name} · ` : ''}${took(r.started, r.finished, now()) || 'just started'} so far${t ? `, usually ${fmtBuildTime(t)}` : ''}`;
  }
</script>

{#if running.length || waiting.length}
  <Card title={running.length ? 'Running now' : 'Waiting'} subtitle={atOnce ? `${countWords(atOnce, 'build')} can run at once.` : undefined}>
    {#snippet actions()}
      {#if running.length}<Badge tone="info">{#snippet icon()}<Loader size={13} />{/snippet}{running.length} running</Badge>{/if}
      {#if waiting.length}<Badge tone="sleep">{#snippet icon()}<Moon size={13} />{/snippet}{waiting.length} waiting</Badge>{/if}
    {/snippet}
    {#each [...running, ...waiting] as r (r.id)}
      <div class="run" class:on={r.state === 'running'}>
        <div class="c-item"><span>{r.subject || 'Build'}</span><span><code>{r.repo}</code> · <code>{r.ref}</code> · <code>{r.commit.slice(0, 8)}</code> · {r.state === 'queued' ? `waiting since ${fmtAgo(r.at)}` : startedBy(r)}</span></div>
        <div class="how muted c-small">
          {#if r.state === 'running'}<StepBars steps={r.steps} /><span>{progress(r)}</span>
          {:else}<span>{power.state === 'awake' ? (running.length ? 'Next in line.' : 'Starts in a moment.') : `Starts when ${mode.server} is awake.`}</span>{/if}
        </div>
        <div class="c-end">
          <Button size="sm" variant="ghost" label="Watch" aria-label="Watch the build of {r.repo}" onclick={() => (location.hash = gitHref({ repo: r.repo, tab: 'build', build: r.id }))}>{#snippet icon()}<Eye />{/snippet}</Button>
          <Button size="sm" variant="danger" label={r.state === 'queued' ? 'Cancel…' : 'Stop…'} aria-label="{r.state === 'queued' ? 'Cancel' : 'Stop'} the build of {r.repo}" onclick={() => confirmCancel(r, () => void loadAllBuilds())}>{#snippet icon()}<Square />{/snippet}</Button>
        </div>
      </div>
    {/each}
    {#if waiting.length && power.state === 'asleep' && mode.wake}
      <div class="c-row"><Button size="sm" onclick={() => confirmWake()}>{#snippet icon()}<Sun />{/snippet}Wake {mode.server}…</Button></div>
    {/if}
  </Card>
{/if}

<style>
  .run { display: flex; align-items: center; gap: 12px 20px; flex-wrap: wrap; padding: 14px 16px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
  .on { border-color: color-mix(in oklab, var(--accent) 45%, var(--border)); }
  .how { flex: 1 1 240px; display: flex; flex-direction: column; gap: 8px; }
</style>
