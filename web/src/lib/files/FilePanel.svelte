<script lang="ts">
  // What is ticked, or the open folder: who can do what with it, and how it
  // got here.
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import { fmtBytes, fmtNum } from '../format';
  import { fmtDayTime } from '../time.svelte';
  import { Lock } from '../icons';
  import EntryIcon from './EntryIcon.svelte';
  import { join, mayChange, mayRead, rwx, sumOf, WHO, withMode, type Entry, type Listing, type Sizes } from './files';
  import type { Transfer } from './transfers';
  let { list, picked, why, busy, history, sizes, counting, permit }: {
    list: Listing; picked: Entry[];
    /** Why permissions can't be changed here, or ''. */
    why: string; busy: boolean; history: Transfer[];
    sizes: Sizes | null; counting: boolean;
    permit: (list: Entry[], mode: string, words: string[]) => void;
  } = $props();
  const about = $derived(picked.length ? picked : [list.self]);
  const one = $derived(about.length === 1 ? about[0] : null);
  const same = $derived(about.every((e) => e.mode === about[0].mode && (e.type === 'folder') === (about[0].type === 'folder') && e.owner === about[0].owner && e.group === about[0].group));
  const folder = $derived(about[0].type === 'folder');
  let draft = $state('');
  $effect(() => { draft = about[0].mode; });
  const people = $derived([[about[0].owner, 'Owner'], [about[0].group, 'Group'], ['Everyone else', 'Apps included']]);
  const words = $derived(WHO.flatMap((_, i) => {
    const say = (m: string) => (mayChange(m, i) ? 'read and change' : mayRead(m, i) ? 'read' : 'do nothing with');
    return draft && say(draft) !== say(about[0].mode) ? [`${i === 2 ? 'Everyone else' : people[i][0]} can ${say(draft)} ${about.length === 1 ? 'it' : 'them'}`] : [];
  }));
  const came = $derived(one && picked.length ? history.find((t) => t.path === join(list.path, one.name)) : null);
  const total = $derived(picked.length ? sumOf(picked) : (sizes?.total ?? sumOf(list.entries)));
  const folders = $derived((picked.length ? picked : list.entries).some((e) => e.type === 'folder'));
  const much = $derived(folders && total.more && counting ? 'Counting…' : `${total.more ? 'over ' : ''}${fmtBytes(total.size, true, true)}${folders ? ` · ${fmtNum(total.files)} ${total.files === 1 ? 'file' : 'files'}` : ''}`);
</script>

<Card>
  <div class="top">
    <span class="tile"><EntryIcon entry={about[0]} size={20} /></span>
    <div class="c-item"><strong>{one ? one.name : `${about.length} selected`}</strong><span>{!picked.length ? 'This folder · ' : ''}{much}</span></div>
  </div>
  {#if one && picked.length}<p class="c-small muted">Changed {fmtDayTime(new Date(one.modified))}</p>{/if}
  <div class="who">
    <h3 class="c-eyebrow">Permissions</h3>
    {#if same}
      <table>
        <thead><tr><td></td><th scope="col">Read</th><th scope="col">Change</th></tr></thead>
        <tbody>
          {#each people as [who, what], i}
            <tr>
              <th scope="row"><b class="c-wrap">{who}</b><small>{what}</small></th>
              <td><input type="checkbox" aria-label="{who} can read" checked={mayRead(draft || '000', i)} disabled={!!why || busy} onchange={(e) => (draft = withMode(draft, folder, i, 'read', e.currentTarget.checked))} /></td>
              <td><input type="checkbox" aria-label="{who} can change" checked={mayChange(draft || '000', i)} disabled={!!why || busy} onchange={(e) => (draft = withMode(draft, folder, i, 'change', e.currentTarget.checked))} /></td>
            </tr>
          {/each}
        </tbody>
      </table>
      <p class="c-small faint">Mode: <code>{rwx(draft || about[0].mode)}</code> · <code>{about[0].owner}:{about[0].group}</code></p>
    {:else}<p class="c-small muted">These have different permissions. Change them one at a time.</p>{/if}
  </div>
  {#if why}<p class="c-note"><Lock />{why}</p>
  {:else if same}<div class="c-end"><Button size="sm" disabled={!words.length || busy} onclick={() => permit(about, draft, words)}>{#snippet icon()}<Lock />{/snippet}Change permissions…</Button>{#if words.length}<Button size="sm" variant="ghost" onclick={() => (draft = about[0].mode)}>Reset</Button>{/if}</div>{/if}
  {#if came}
    <div class="c-tight"><h3 class="c-eyebrow">History</h3><p class="c-small muted">{came.received ? 'Received' : 'Sent'} over {came.via === 'Panel' ? 'this panel' : came.via} by {came.who}, {fmtDayTime(new Date(came.at))}.</p><a class="c-link" href="#/files">File transfer</a></div>
  {/if}
</Card>

<style>
  .top { display: flex; align-items: center; gap: 12px; }
  .tile { flex: none; display: grid; place-items: center; width: 40px; height: 40px; border-radius: 12px; background: var(--accent-soft); }
  .who { display: flex; flex-direction: column; gap: 8px; }
  table { width: 100%; border-collapse: collapse; }
  thead th { font-size: 0.8rem; font-weight: 500; color: var(--text-muted); width: 58px; text-align: center; padding-bottom: 4px; }
  tbody th { text-align: left; padding: 8px 0; font-size: 0.9rem; display: flex; flex-direction: column; }
  tbody tr { border-bottom: 1px solid var(--border); }
  tbody td { text-align: center; }
  small { color: var(--text-muted); font-weight: 400; font-size: 0.834rem; }
  input { width: 18px; height: 18px; accent-color: var(--accent); }
</style>
