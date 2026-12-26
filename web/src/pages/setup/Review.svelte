<script lang="ts">
  import Head from './Head.svelte';
  import Note from './Note.svelte';
  import Card from '../../lib/components/Card.svelte';
  import Button from '../../lib/components/Button.svelte';
  import { mode } from '../../lib/api.svelte';
  import { confirmWake } from '../../lib/state/actions';
  import { power } from '../../lib/state/power.svelte';
  import { Check, Plus, Sun } from '../../lib/icons';
  import { chosenApps, goStep, problem, refreshSetup, review, wizard } from '../../lib/setup/wizard.svelte';

  const groups = $derived(review());
  const n = $derived(groups.flatMap((g) => g.lines).filter((l) => l.change).length);
  const bad = $derived(problem());
  const v = $derived(wizard.view!);

  // The window may have closed, or the server reported, since setup opened.
  $effect(() => void refreshSetup());
</script>

<Head title="Review" lede="Nothing on {mode.server} has changed yet." />

{#if bad}
  <Note title="Check one answer" tone="bad"><span>{bad.text}</span><Button size="sm" onclick={() => goStep(bad.step)}>Fix</Button></Note>
{/if}

<div class="c-grid" style="--min: 340px">
  {#each groups as g (g.step)}
    <Card title={g.title}>
      {#snippet actions()}<button class="c-link" onclick={() => goStep(g.step)} aria-label="Change {g.title}">Change</button>{/snippet}
      <ul>
        {#each g.lines as l (l.text)}
          <li class:change={l.change}>{#if l.change}<Plus size={14} strokeWidth={2.2} aria-hidden="true" />{:else}<Check size={14} strokeWidth={2.2} aria-hidden="true" />{/if}<span>{#if l.change}<span class="sr-only">Will change: </span>{/if}{l.text}</span></li>
        {/each}
      </ul>
    </Card>
  {/each}
</div>

{#if !v.server}
  <Note title="Waiting for {mode.server}'s first report" tone="warn"><span>You can finish once it arrives.</span></Note>
{:else if mode.live && power.state !== 'awake'}
  <Note title="{mode.server} is asleep" tone="warn">
    <span>Wake it to apply these changes.</span>
    {#if power.state === 'asleep'}<Button size="sm" onclick={() => confirmWake()}>{#snippet icon()}<Sun />{/snippet}Wake {mode.server}</Button>{/if}
  </Note>
{:else}
  <Note title={n === 0 ? 'Nothing will change' : `${n} ${n === 1 ? 'thing' : 'things'} will change`}>
    <span>
      {#if n}Marked with a plus.
      {:else}Everything is already set this way.{/if}
      {#if chosenApps().length}Installing apps can take a few minutes. You don't have to wait here.{/if}
      {#if v.server.window || v.gateway?.window}After this, switching on more pages has to be allowed in the terminal.{/if}
    </span>
  </Note>
{/if}

<style>
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; gap: 10px; align-items: flex-start; font-size: 0.9rem; line-height: 1.45; color: var(--text-muted); overflow-wrap: anywhere; }
  li :global(svg) { flex: none; margin-top: 3px; color: var(--text-faint); }
  .change { color: var(--text); }
  .change :global(svg) { color: var(--accent); }
</style>
