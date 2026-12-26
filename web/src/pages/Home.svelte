<script lang="ts">
  import Board from '../lib/layout/Board.svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import AppTiles from '../lib/home/AppTiles.svelte';
  import AskCard from '../lib/home/AskCard.svelte';
  import AsleepHome from '../lib/home/AsleepHome.svelte';
  import ChangesCard from '../lib/home/ChangesCard.svelte';
  import EditHome from '../lib/home/EditHome.svelte';
  import NeedsCard from '../lib/home/NeedsCard.svelte';
  import PowerCard from '../lib/home/PowerCard.svelte';
  import StatCards from '../lib/home/StatCards.svelte';
  import { isOn, sections } from '../lib/home/sections';
  import { has, mode, sleeps } from '../lib/api.svelte';
  import { tilesFor } from '../lib/apps';
  import { inWords, needs } from '../lib/needs';
  import { activeBoard, boards, OVERVIEW } from '../lib/state/layout.svelte';
  import { live } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { store } from '../lib/state/store.svelte';
  import { go, ui } from '../lib/state/ui.svelte';
  import { fmtTime } from '../lib/time.svelte';
  import { Check, LayoutGrid, Pencil, Plus } from '../lib/icons';

  let { onAddWidget }: { onAddWidget: () => void } = $props();
  let width = $state(0);
  let editing = $state(false);
  $effect(() => {
    if (width) ui.boardDevice = width < 600 ? 'phone' : width < 1000 ? 'tablet' : 'desktop';
  });
  const board = $derived(activeBoard());
  const items = $derived(board?.layouts[ui.boardDevice] ?? []);
  const phone = $derived(ui.device === 'phone');

  const title = $derived(
    power.state === 'asleep' ? `${mode.server} is asleep`
    : power.state === 'waking' ? `${mode.server} is waking up`
    : power.state === 'unreachable' ? `No word from ${mode.server}`
    : `${mode.server} is ${sleeps() ? 'awake' : 'running'}`,
  );
  const lede = $derived.by(() => {
    const waiting = needs();
    const n = waiting.length;
    const w = n ? ` ${n === 1 ? 'One thing is' : `${inWords(n)} things are`} waiting for you below.` : '';
    if (power.state === 'asleep') return 'Wake it when you need it, or let the schedule do it.';
    if (power.state === 'waking') return 'Your apps come back by themselves.';
    if (power.state === 'unreachable') return `${power.lastSnapshot.getTime() > 0 ? `Its last report came at ${fmtTime(power.lastSnapshot)}.` : 'It has not reported yet.'} Check cirrusux-agent.service on it.`;
    const up = live.containers.filter((c) => c.health !== 'exited' && !c.leftover).length;
    const apps = up ? `${inWords(up)} app${up === 1 ? ' is' : 's are'} running` : 'It is up';
    return `${apps}${waiting.some((x) => x.tone === 'bad') ? '.' : ' and nothing is wrong.'}${w}`;
  });
  const hasApps = $derived(tilesFor(live.containers, store.installed, store.catalogue).length > 0);
  const show = $derived(sections().filter((s) => isOn(s.id) && !(power.state === 'asleep' && s.id === 'power')));
</script>

<div class="c-page" bind:clientWidth={width}>
  {#if boards.list.length}
    <div class="tabs" role="tablist" aria-label="Boards">
      <button role="tab" aria-selected={!board} onclick={() => { boards.active = OVERVIEW; ui.editLayout = false; }}>Overview</button>
      {#each boards.list as b (b.id)}<button role="tab" aria-selected={board?.id === b.id} onclick={() => (boards.active = b.id)}>{b.name}</button>{/each}
    </div>
  {/if}

  {#if board}
    <PageHead title={board.name} lede={ui.editLayout ? `Drag the grip to move a widget and the corner to resize it. This is the ${ui.boardDevice} layout; phone, tablet and desktop each keep their own.` : undefined}>
      {#snippet actions()}
        {#if ui.editLayout}<Button onclick={onAddWidget}>{#snippet icon()}<Plus />{/snippet}Add a widget</Button>{/if}
        <Button variant={ui.editLayout ? 'primary' : 'ghost'} aria-pressed={ui.editLayout} onclick={() => (ui.editLayout = !ui.editLayout)}>{#snippet icon()}{#if ui.editLayout}<Check />{:else}<Pencil />{/if}{/snippet}{ui.editLayout ? 'Done' : 'Edit layout'}</Button>
      {/snippet}
    </PageHead>
    {#if items.length}
      <Board {items} device={ui.boardDevice} editing={ui.editLayout} />
    {:else}
      <Card title="This board is empty" subtitle="Add widgets to build its {ui.boardDevice} layout.">
        <div><Button variant="primary" onclick={() => { ui.editLayout = true; onAddWidget(); }}>{#snippet icon()}<Plus />{/snippet}Add a widget</Button></div>
      </Card>
    {/if}
  {:else}
    {#if !phone}
      <PageHead {title} {lede}>
        {#snippet actions()}<Button variant="ghost" onclick={() => (editing = true)}>{#snippet icon()}<LayoutGrid />{/snippet}Edit this page</Button>{/snippet}
      </PageHead>
    {:else}<h1 class="sr-only">{title}</h1>{/if}

    {#if power.state === 'asleep'}<AsleepHome />{/if}
    <div class="sections">
      {#each show as s (s.id)}
        <div class="sec" class:half={s.half}>
          {#if s.id === 'power'}
            <PowerCard />
          {:else if s.id === 'needs'}
            <NeedsCard />
          {:else if s.id === 'apps'}
            <Card title="Your apps" subtitle={phone ? undefined : power.state === 'asleep' ? `Opening one asks to wake ${mode.server} first.` : `Open in a new tab on ${mode.serverHost}.`}>
              {#snippet actions()}{#if has('apps') && !phone}<Button size="sm" onclick={() => go('apps')}>{#snippet icon()}<Plus />{/snippet}Add an app</Button>{/if}{/snippet}
              {#if hasApps}<AppTiles />{:else}<p class="muted">No apps yet.{#if has('apps')}{' '}<a href="#/apps">Open CirrusStore</a> to add one.{/if}</p>{/if}
            </Card>
          {:else if s.id === 'stats'}
            <StatCards />
          {:else if s.id === 'changes'}
            <ChangesCard />
          {:else if s.id === 'ask' && (mode.assistant.enabled || !mode.live)}
            <AskCard />
          {/if}
        </div>
      {/each}
    </div>
    {#if phone}<Button variant="ghost" onclick={() => (editing = true)}>{#snippet icon()}<LayoutGrid />{/snippet}Edit this page</Button>{/if}
  {/if}
</div>

<EditHome bind:open={editing} />

<style>
  .tabs { display: flex; gap: 4px; overflow-x: auto; scrollbar-width: none; }
  .tabs button { flex: none; min-height: 34px; padding: 0 14px; border: 1px solid transparent; border-radius: 999px; background: none; color: var(--text-muted); font-weight: 600; font-size: 0.9rem; }
  .tabs button:hover { color: var(--text); background: var(--hover); }
  .tabs [aria-selected='true'] { color: var(--text); background: var(--surface-2); border-color: var(--border); }
  .sections { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 24px 16px; align-items: start; }
  .sec { grid-column: 1 / -1; min-width: 0; }
  .sec.half { grid-column: auto; }
  .sec:empty { display: none; }
  @media (max-width: 899px) { .sec.half { grid-column: 1 / -1; } .sections { gap: 16px; } }
</style>
