<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import ChangeRow from '../lib/activity/ChangeRow.svelte';
  import { byPerson, undoable } from '../lib/activity/words';
  import { asText, byDay } from '../lib/activity/days';
  import { mode } from '../lib/api.svelte';
  import { live } from '../lib/state/live.svelte';
  import { fetchChanges } from '../lib/sync.svelte';
  import { fmtDay, fmtDayTime, localMidnight, now } from '../lib/time.svelte';
  import { Download, Lock } from '../lib/icons';

  type Show = 'all' | 'you' | 'self' | 'undo';
  const MAX = 1000;
  let show = $state<Show>('all');
  let far = $state<typeof live.changelog | null>(null);
  let find = $state('');
  let days = $state(14);

  // The rest of the panel keeps only the latest hundred; this page asks
  // for more, again whenever something new arrives.
  const newest = $derived(live.changelog[0]?.at.getTime() ?? 0);
  $effect(() => {
    void newest;
    if (mode.live) fetchChanges(MAX).then((l) => (far = l), () => (far = null));
  });

  const all = $derived(far ?? live.changelog);
  const hits = $derived(
    all.filter((e) => (show === 'all' || (show === 'undo' ? undoable(e) : byPerson(e) === (show === 'you'))) && `${e.what} ${e.who}`.toLowerCase().includes(find.trim().toLowerCase())),
  );
  const groups = $derived(byDay(hits, (d) => localMidnight(d).getTime()));
  const today = $derived(localMidnight(now()).getTime());

  function download() {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([asText(hits, fmtDayTime)], { type: 'text/plain' }));
    a.download = `cirrusux-activity-${now().toISOString().slice(0, 10)}.txt`;
    a.click();
    URL.revokeObjectURL(a.href);
  }
</script>

<div class="c-page">
  <PageHead title="Everything that changed" lede="Each change to {mode.server}, who made it and when. Where a change can be reversed, the undo is right beside it." />

  <div class="c-between">
    <Segmented label="Which changes" bind:value={show} options={[{ value: 'all', label: 'Everything' }, { value: 'you', label: 'Changes you made' }, { value: 'self', label: 'Everyone and everything else' }, { value: 'undo', label: 'Can be undone' }]} />
    <div class="c-row">
      <input class="c-input" type="search" bind:value={find} placeholder="Find a change" aria-label="Find a change" />
      <Button variant="ghost" disabled={!hits.length} onclick={download}>{#snippet icon()}<Download />{/snippet}Download as a file</Button>
    </div>
  </div>

  {#each groups.slice(0, days) as g (g.day)}
    <section class="c-tight">
      <h2 class="c-eyebrow">{g.day === today ? 'Today, ' : ''}{fmtDay(new Date(g.day))}</h2>
      <Card><ul class="c-list">{#each g.list as e (e)}<ChangeRow entry={e} full />{/each}</ul></Card>
    </section>
  {:else}
    <Card><p class="muted">{all.length ? 'No change matches.' : 'Nothing has changed yet.'}</p></Card>
  {/each}
  {#if groups.length > days}<div><Button onclick={() => (days += 30)}>Show earlier days</Button></div>{/if}

  <p class="c-note"><Lock />Kept in the panel's log on {mode.gateway}. An entry is never edited or removed here, and an undo is written as a new entry.{all.length >= MAX ? ` This page shows the newest ${MAX}.` : ''}</p>
</div>

<style>
  .c-input { width: 200px; }
  @media (max-width: 639px) { .c-input { width: 100%; } }
</style>
