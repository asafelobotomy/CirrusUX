<script lang="ts">
  // A build's steps as short bars, one a step.
  import { stateText, type StepStatus } from './builds';
  let { steps }: { steps: StepStatus[] } = $props();
  const label = $derived(steps.map((s) => `${s.name}: ${stateText(s.state).toLowerCase()}`).join(', '));
</script>

{#if steps?.length}<span class="bars" role="img" aria-label={label} title={label}>{#each steps as s (s.name)}<i class={s.state}></i>{/each}</span>{:else}<span class="faint">None ran</span>{/if}

<style>
  .bars { display: inline-flex; gap: 4px; }
  i { width: 22px; height: 6px; border-radius: 3px; background: var(--surface-3); }
  .passed { background: var(--ok); } .failed { background: var(--bad); } .running { background: var(--accent); }
</style>
