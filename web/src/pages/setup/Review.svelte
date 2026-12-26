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

<Head title="Check it over" lede="This is everything setup will do. Nothing on {mode.server} has changed yet." />

{#if bad}
  <Note title="One answer needs another look" tone="bad"><span>{bad.text}</span><Button size="sm" onclick={() => goStep(bad.step)}>Go there</Button></Note>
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
  <Note title="Waiting for {mode.server}'s first report" tone="warn"><span>Setup can be applied as soon as it arrives.</span></Note>
{:else if mode.live && power.state !== 'awake'}
  <Note title="{mode.server} isn't awake" tone="warn">
    <span>These changes are made on the server, so it has to be awake first.</span>
    {#if power.state === 'asleep'}<Button size="sm" onclick={() => confirmWake()}>{#snippet icon()}<Sun />{/snippet}Wake {mode.server}</Button>{/if}
  </Note>
{:else}
  <Note title={n === 0 ? 'Nothing will change' : `${n} ${n === 1 ? 'thing' : 'things'} will change`}>
    <span>
      {#if n}The ones marked with a plus. Everything else is already how you chose. Each change is written down in Activity.
      {:else}Everything is already how you chose.{/if}
      {#if chosenApps().length}Installing apps can take a few minutes; you don't have to wait for it here.{/if}
      {#if v.server.window || v.gateway?.window}Finishing also closes the setup window: after that, switching on more pages needs a go-ahead in the terminal.{/if}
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
