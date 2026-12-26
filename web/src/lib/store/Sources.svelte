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
  import { EXPIRY_WARNING_DAYS, daysLeft, sourceLabel, type StoreSource } from '../catalogue';
  import { store } from '../state/store.svelte';
  import { fmtAgo, now } from '../time.svelte';

  const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
  const host = (url: string) => { try { return new URL(url).host; } catch { return url; } };
  const soon = (s: StoreSource) => { const d = daysLeft(s, now()); return s.status === 'ok' && d !== null && d < EXPIRY_WARNING_DAYS ? d : null; };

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

<Card title="App sources" subtitle="Catalogues {mode.server} trusts, besides the built-in apps." info="A new source can only be added on the server itself, so nobody can do it through the panel.">
  {#if !store.sources.list.length}
    <p class="muted">Built-in apps only.</p>
  {:else}
    <ul class="c-list">
      {#each store.sources.list as s (s.name)}
        <li>
          <IconTile tone={s.official ? 'accent' : 'neutral'}>{#if s.official}<Store />{:else}<Users />{/if}</IconTile>
          <div class="c-item">
            <span>{sourceLabel(s.name)}</span>
            <span>{s.official ? 'Official' : 'Added by root on the server'}{s.status === 'ok' ? ` · ${plural(s.apps, 'app')}` : ''}{s.checked ? ` · checked ${fmtAgo(new Date(s.checked))}` : ''}</span>
            {#if s.status === 'ok' && s.expires}
              {#if soon(s) !== null}
                <span class="c-warn">Signed until {day(s.expires)}, {plural(Math.max(soon(s) ?? 0, 0), 'day')} from now. Check for new apps to get a fresh copy.</span>
              {:else}
                <span>Signed until {day(s.expires)}</span>
              {/if}
            {/if}
            {#if s.status === 'ok' && s.via}<span>Read from its second address, {host(s.via)}</span>{/if}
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
      <summary>Check a new source</summary>
      <AddSource />
      <p class="c-small faint">To remove one, take it out of <code>STORE_SOURCES</code> and apply the store module again. For CirrusStore's own, set <code>STORE_OFFICIAL=no</code>.</p>
    </details>
  {/if}
  <p class="c-note"><Info />Sources are added on {mode.server} itself, not here.</p>
</Card>

<style>
  summary { cursor: pointer; font-size: 0.867rem; color: var(--text-muted); }
  .c-item details { font-size: 0.834rem; }
  .c-item code { display: block; overflow-wrap: anywhere; }
  .add { border-top: 1px solid var(--border); padding-top: 14px; }
</style>
