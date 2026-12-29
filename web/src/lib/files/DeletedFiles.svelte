<script lang="ts">
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import { fmtBytes } from '../format';
  import { fmtDayTime } from '../time.svelte';
  import { mode } from '../api.svelte';
  import EntryIcon from './EntryIcon.svelte';
  import { baseOf, dirOf, mayChangeAt, type Deleted } from './files';
  import { fm, purge, purgeAll, restore } from './manager.svelte';
  let { list, readOnly }: { list: Deleted[]; readOnly: boolean } = $props();
  const may = (d: Deleted) => !readOnly && !fm.busy && mayChangeAt(mode.may.files, mode.folders, d.path);
  const rows = $derived([...list].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)));
  const mine = $derived(rows.filter(may));
</script>

<Card title="Deleted files" subtitle="Kept until you restore them or delete them for good." info="Only what you delete on this page is kept. Files deleted over SFTP or by an app are not.">
  {#snippet actions()}{#if rows.length > 1}<Button size="sm" variant="danger" disabled={!mine.length} onclick={() => purgeAll(mine)}>Empty…</Button>{/if}{/snippet}
  {#if rows.length}
    <div class="c-scroll"><table class="c-table">
      <thead><tr><th scope="col">Name</th><th scope="col">Size</th><th scope="col">Deleted</th><th scope="col"><span class="sr-only">What to do</span></th></tr></thead>
      <tbody>{#each rows as d (d.id)}
        <tr>
          <th scope="row"><span class="n"><EntryIcon entry={{ name: baseOf(d.path), type: d.type === 'folder' ? 'folder' : 'file' }} /><span class="c-item"><span>{baseOf(d.path)}</span><code>{dirOf(d.path)}</code></span></span></th>
          <td class="mono">{d.type === 'folder' && !d.counted ? '–' : (d.more ? 'over ' : '') + fmtBytes(d.size, true, true)}</td><td>{fmtDayTime(new Date(d.at))}{d.by ? ` by ${d.by}` : ''}</td>
          <td class="r"><span class="b"><Button size="sm" disabled={!may(d)} onclick={() => void restore(d)}>Restore</Button><Button size="sm" variant="danger" disabled={!may(d)} onclick={() => purge(d)}>Delete for good…</Button></span></td>
        </tr>
      {/each}</tbody>
    </table></div>
  {:else}<p class="muted">Nothing here.</p>{/if}
</Card>

<style>
  .n { display: flex; align-items: center; gap: 10px; }
  .n code { font-weight: 400; }
  .b { display: inline-flex; gap: 8px; }
</style>
