<script lang="ts">
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import { fmtBytes } from '../format';
  import { fmtDayTime } from '../time.svelte';
  import { mode } from '../api.svelte';
  import EntryIcon from './EntryIcon.svelte';
  import { baseOf, dirOf, mayChangeAt, type Deleted } from './files';
  import { fm, purge, restore } from './manager.svelte';
  let { list, readOnly }: { list: Deleted[]; readOnly: boolean } = $props();
  const may = (d: Deleted) => !readOnly && !fm.busy && mayChangeAt(mode.may.files, mode.folders, d.path);
  const rows = $derived([...list].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)));
</script>

<Card title="Deleted files" subtitle="What was deleted here stays on its own disk until you put it back or delete it for good. Files deleted over SFTP or by an app aren't kept.">
  {#if rows.length}
    <div class="c-scroll"><table class="c-table">
      <thead><tr><th scope="col">Name</th><th scope="col">Size</th><th scope="col">Deleted</th><th scope="col"><span class="sr-only">What to do</span></th></tr></thead>
      <tbody>{#each rows as d (d.id)}
        <tr>
          <th scope="row"><span class="n"><EntryIcon entry={{ name: baseOf(d.path), type: d.type === 'folder' ? 'folder' : 'file' }} /><span class="c-item"><span>{baseOf(d.path)}</span><code>{dirOf(d.path)}</code></span></span></th>
          <td class="mono">{fmtBytes(d.size, true, true)}</td><td>{fmtDayTime(new Date(d.at))}{d.by ? ` by ${d.by}` : ''}</td>
          <td class="r"><span class="b"><Button size="sm" disabled={!may(d)} onclick={() => restore(d)}>Put back</Button><Button size="sm" variant="danger" disabled={!may(d)} onclick={() => purge(d)}>Delete for good…</Button></span></td>
        </tr>
      {/each}</tbody>
    </table></div>
  {:else}<p class="muted">Nothing has been deleted.</p>{/if}
</Card>

<style>
  .n { display: flex; align-items: center; gap: 10px; }
  .n code { font-weight: 400; }
  .b { display: inline-flex; gap: 8px; }
</style>
