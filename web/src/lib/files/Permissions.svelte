<script lang="ts">
  // The sidebar's Permissions tab: who can read and change what is picked,
  // or the open folder.
  import { untrack } from 'svelte';
  import Button from '../components/Button.svelte';
  import { Lock } from '../icons';
  import { mayChange, mayRead, rwx, specialNote, WHO, withMode, type Entry } from './files';
  let { about, why, busy, permit }: {
    about: Entry[];
    /** Why permissions can't be changed here, or ''. */
    why: string; busy: boolean;
    permit: (list: Entry[], mode: string, words: string[]) => void;
  } = $props();
  const same = $derived(about.every((e) => e.mode === about[0].mode && (e.type === 'folder') === (about[0].type === 'folder') && e.owner === about[0].owner && e.group === about[0].group && (e.special ?? '') === (about[0].special ?? '')));
  const folder = $derived(about[0].type === 'folder');
  const which = $derived(about.map((e) => `${e.name}/${e.mode}`).join('/'));
  let draft = $state('');
  // Only for something else, not when a folder's size comes in.
  $effect(() => { void which; draft = untrack(() => about[0].mode); });
  const people = $derived([[about[0].owner, 'Owner'], [about[0].group, 'Group'], ['Everyone else', 'Apps included']]);
  // The owner and the group often have the same name: a screen reader needs to hear which box is whose.
  const named = (i: number) => (i === 2 ? 'Everyone else' : `${people[i][1]} ${people[i][0]}`);
  // A folder keeps its special bits when its permissions change; a program loses them.
  const special = $derived(about[0].special ?? '');
  const note = $derived(specialNote(special, folder));
  const words = $derived(WHO.flatMap((_, i) => {
    const say = (m: string) => (mayChange(m, i) ? 'read and change' : mayRead(m, i) ? 'read' : 'do nothing with');
    return draft && say(draft) !== say(about[0].mode) ? [`${i === 2 ? 'Everyone else' : people[i][0]} can ${say(draft)} ${about.length === 1 ? 'it' : 'them'}`] : [];
  }));
</script>

{#if same}
  <table>
    <thead><tr><td></td><th scope="col">Read</th><th scope="col">Change</th></tr></thead>
    <tbody>
      {#each people as [who, what], i}
        <tr>
          <th scope="row"><b class="c-wrap">{who}</b><small>{what}</small></th>
          <td><input type="checkbox" aria-label="{named(i)} can read" checked={mayRead(draft || '000', i)} disabled={!!why || busy} onchange={(e) => (draft = withMode(draft, folder, i, 'read', e.currentTarget.checked))} /></td>
          <td><input type="checkbox" aria-label="{named(i)} can change" checked={mayChange(draft || '000', i)} disabled={!!why || busy} onchange={(e) => (draft = withMode(draft, folder, i, 'change', e.currentTarget.checked))} /></td>
        </tr>
      {/each}
    </tbody>
  </table>
  <p class="c-small faint">Mode: <code>{rwx(draft || about[0].mode, folder ? special.replace('u', '') : draft && draft !== about[0].mode ? '' : special)}</code> · <code>{about[0].owner}:{about[0].group}</code></p>
  {#if note}<p class="c-small muted">{note}</p>{/if}
{:else}<p class="c-small muted">These have different permissions. Change them one at a time.</p>{/if}
{#if why}<p class="c-note"><Lock />{why}</p>
{:else if same}<div class="c-end"><Button size="sm" disabled={!words.length || busy} onclick={() => permit(about, draft, words)}>{#snippet icon()}<Lock />{/snippet}Change permissions…</Button>{#if words.length}<Button size="sm" variant="ghost" onclick={() => (draft = about[0].mode)}>Reset</Button>{/if}</div>{/if}

<style>
  table { width: 100%; border-collapse: collapse; }
  thead th { font-size: 0.8rem; font-weight: 500; color: var(--text-muted); width: 58px; text-align: center; padding-bottom: 4px; }
  tbody th { text-align: left; padding: 8px 0; font-size: 0.9rem; display: flex; flex-direction: column; }
  tbody tr { border-bottom: 1px solid var(--border); }
  tbody td { text-align: center; }
  small { color: var(--text-muted); font-weight: 400; font-size: 0.834rem; }
  input { width: 18px; height: 18px; accent-color: var(--accent); }
</style>
