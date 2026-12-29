<script lang="ts">
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import IconTile from '../components/IconTile.svelte';
  import Segmented from '../components/Segmented.svelte';
  import { fmtBytes } from '../format';
  import { fmtDayTime } from '../time.svelte';
  import { Check, CircleX, Download, Square, Upload } from '../icons';
  import { baseOf, dirOf } from './files';
  import { toCSV, wentWrong, type Transfer } from './transfers';
  let { list, note }: { list: Transfer[]; note: string } = $props();
  let show = $state<'all' | 'received' | 'sent' | 'failed'>('all');
  let shown = $state(10);
  const rows = $derived(list.filter((t) => show === 'all' || (show === 'failed' ? wentWrong(t) : !t.failed && t.received === (show === 'received'))));
  function save(): void {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([toCSV(rows)], { type: 'text/csv' }));
    a.download = 'transfers.csv';
    a.click();
    URL.revokeObjectURL(a.href);
  }
</script>

<Card title="Transfers" subtitle={note}>
  {#snippet actions()}
    <Segmented label="Which transfers" bind:value={() => show, (v) => { show = v; shown = 10; }} options={[{ value: 'all', label: 'All' }, { value: 'received', label: 'Received' }, { value: 'sent', label: 'Sent' }, { value: 'failed', label: 'Failed' }]} />
    <Button variant="ghost" label="Download list" disabled={!rows.length} onclick={save}>{#snippet icon()}<Download />{/snippet}</Button>
  {/snippet}
  {#if rows.length}
    <div class="c-scroll"><table class="c-table" style:--min-table="760px">
      <thead><tr><th scope="col">File</th><th scope="col">Who</th><th scope="col">How</th><th scope="col">Size</th><th scope="col">When</th><th scope="col">Result</th></tr></thead>
      <tbody>{#each rows.slice(0, shown) as t}
        <tr>
          <th scope="row"><span class="f"><IconTile tone={t.received ? 'accent' : 'sleep'} size={30}>{#if t.received}<Download />{:else}<Upload />{/if}</IconTile><span class="c-item"><span><span class="sr-only">{t.received ? 'Received' : 'Sent'} </span>{baseOf(t.path)}</span><code>{dirOf(t.path)}</code></span></span></th>
          <td>{t.who}{#if t.from}<small class="mono">{t.from}</small>{/if}</td>
          <td><Badge>{t.via}</Badge></td>
          <td class="mono nw">{fmtBytes(t.bytes, true, true)}</td>
          <td class="nw">{fmtDayTime(new Date(t.at))}</td>
          <td>{#if t.stopped}<Badge>{#snippet icon()}<Square size={12} />{/snippet}Stopped</Badge>{:else if t.failed}<span title={t.error}><Badge tone="bad">{#snippet icon()}<CircleX size={12} />{/snippet}{t.bytes ? 'Stopped early' : 'Failed'}</Badge></span>{:else}<Badge tone="ok">{#snippet icon()}<Check size={12} />{/snippet}Done</Badge>{/if}</td>
        </tr>
      {/each}</tbody>
    </table></div>
    <div class="c-between"><span class="c-small muted">Showing {Math.min(shown, rows.length)} of {rows.length}</span>{#if rows.length > shown}<Button variant="ghost" onclick={() => (shown += 25)}>Show more</Button>{/if}</div>
  {:else}<p class="muted">{show === 'all' ? 'Nothing yet.' : show === 'failed' ? 'Nothing failed.' : `Nothing was ${show}.`}</p>{/if}
</Card>

<style>
  .f { display: flex; align-items: center; gap: 11px; }
  .f code { font-weight: 400; }
  td small { display: block; font-size: 0.8rem; color: var(--text-faint); }
  .nw { white-space: nowrap; }
</style>
