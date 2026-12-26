<script lang="ts">
  // CirrusStore's sources: what the server trusts, and how the last check
  // went. The panel can check a new source, but trusting it is done on the
  // server, never from the panel.
  import AddSource from './AddSource.svelte';
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { can, mode } from '../api.svelte';
  import { plural } from '../git/people';
  import { Info, ShieldCheck, Store, Users } from '../icons';
  import { sourceLabel, type StoreSource } from '../catalogue';
  import { store } from '../state/store.svelte';
  import { fmtAgo } from '../time.svelte';

  const tone = (s: StoreSource) => (s.status === 'ok' ? 'ok' : s.status === 'not-checked' ? 'neutral' : s.status === 'expired' ? 'warn' : 'bad');
  const label: Record<StoreSource['status'], string> = {
    ok: 'Signature checked',
    'not-checked': 'Not checked',
    expired: 'Expired',
    unreachable: 'Not reachable',
    refused: 'Refused',
    unusable: 'Not usable',
  };
</script>

<Card title="Where apps come from" subtitle="Catalogues {mode.server} trusts, besides the apps built into CirrusUX. Adding one is done on the server itself, by an administrator.">
  {#if !store.sources.list.length}
    <p class="muted">Only the built-in apps: {mode.server} hasn't reported any sources{store.host ? '' : ' yet'}.</p>
  {:else}
    <ul class="c-list">
      {#each store.sources.list as s (s.name)}
        <li>
          <IconTile tone={s.official ? 'accent' : 'neutral'}>{#if s.official}<Store />{:else}<Users />{/if}</IconTile>
          <div class="c-item">
            <span>{sourceLabel(s.name)}</span>
            <span>{s.official ? 'Official' : 'Added by root on the server'}{s.status === 'ok' ? ` · ${plural(s.apps, 'app')}` : ''}{s.checked ? ` · checked ${fmtAgo(new Date(s.checked))}` : ''}</span>
            {#if s.detail || s.error}<span class="c-bad">{s.detail || s.error}</span>{/if}
            <details><summary>Address and key</summary>{#if s.url}<code>{s.url}</code>{/if}{#each s.fingerprints as f}<code>{f}</code>{/each}</details>
          </div>
          <Badge tone={tone(s)}>{#snippet icon()}{#if s.status === 'ok'}<ShieldCheck size={12} />{/if}{/snippet}{label[s.status]}</Badge>
        </li>
      {/each}
    </ul>
  {/if}
  {#if can('apps', 'all')}
    <details class="add">
      <summary>Look at a new catalogue</summary>
      <AddSource />
      <p class="c-small faint">To stop trusting one, take it out of <code>STORE_SOURCES</code> and apply the store module again. <code>STORE_OFFICIAL=no</code> leaves CirrusStore's own catalogue out.</p>
    </details>
  {/if}
  <p class="c-note"><Info />The panel can check a catalogue, but it can't make {mode.server} trust one, on purpose.</p>
</Card>

<style>
  summary { cursor: pointer; font-size: 0.867rem; color: var(--text-muted); }
  .c-item details { font-size: 0.834rem; }
  .c-item code { display: block; overflow-wrap: anywhere; }
  .add { border-top: 1px solid var(--border); padding-top: 14px; }
</style>
