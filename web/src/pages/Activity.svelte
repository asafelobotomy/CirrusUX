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
    all.filter((e) => (show === 'all' || (show === 'undo' ? undoable(e) : byPerson(e) === (show === 'you'))) && `${e.what} ${e.who} ${e.result ?? ''}`.toLowerCase().includes(find.trim().toLowerCase())),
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
  <PageHead title="Activity" lede="Every change, who made it and when." />

  <div class="c-between">
    <Segmented label="Which changes" bind:value={show} options={[{ value: 'all', label: 'All' }, { value: 'you', label: 'Yours' }, { value: 'self', label: 'Others' }, { value: 'undo', label: 'Can undo' }]} />
    <div class="c-row">
      <input class="c-input" type="search" bind:value={find} placeholder="Find a change" aria-label="Find a change" />
      <Button variant="ghost" label="Download list" disabled={!hits.length} onclick={download}>{#snippet icon()}<Download />{/snippet}</Button>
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
  {#if groups.length > days}<div><Button onclick={() => (days += 30)}>Show earlier</Button></div>{/if}

  <p class="c-note"><Lock />{all.length >= MAX ? `The newest ${MAX} are shown; older ones are in the audit files in the gateway's data folder. ` : ''}Entries can't be edited or removed. An undo is a new entry.</p>
</div>

<style>
  .c-input { width: 200px; }
  @media (max-width: 639px) { .c-input { width: 100%; } }
</style>
