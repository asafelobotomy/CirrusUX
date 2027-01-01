<script lang="ts">
  // The CirrusUX Vault: every key, token and password CirrusUX keeps, by
  // name. No value ever comes here (docs/SECRETS.md).
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import { ChevronRight, Lock, Trash2, TriangleAlert } from '../lib/icons';
  import { isOwner, mode } from '../lib/api.svelte';
  import { agentCan, live, needsAgent } from '../lib/state/live.svelte';
  import { store } from '../lib/state/store.svelte';
  import { go } from '../lib/state/ui.svelte';
  import { confirmForget, loadVault, vault } from '../lib/state/vault.svelte';
  import { fmtDay } from '../lib/time.svelte';
  import { describe, grouped } from '../lib/vault/describe';

  // Again when an app's password is made or shown.
  $effect(() => {
    void store.logins.map((l) => `${l.app}${l.made}${l.shown}`).join();
    if (isOwner()) void loadVault();
  });

  const groups = $derived(grouped(vault.secrets).filter((g) => g.secrets.length || (g.title === 'Proton Pass' && live.passwords?.copies)));
  const copies = $derived(live.passwords?.copies ?? 0);
</script>

<div class="c-page">
  <PageHead title="CirrusUX Vault" lede="Every key, token and password CirrusUX keeps, encrypted." info="Each stays with the part of CirrusUX that uses it, locked with that part's own key. So someone who takes over the panel can't open them all." />

  {#if !isOwner()}
    <Card><p class="c-note"><Lock /><span>Only the panel's owner can see the Vault.</span></p></Card>
  {:else if vault.error}
    <Card><p class="c-note c-bad" role="alert"><TriangleAlert /><span>{vault.error}</span></p><div><Button onclick={() => void loadVault()}>Try again</Button></div></Card>
  {:else if vault.loaded}
    <p class="c-note"><Lock /><span>Nothing here can be read back. To replace a secret, open where it is used.</span></p>
    {#if !vault.locks}<p class="c-note c-warn"><TriangleAlert /><span>The panel has no key to lock with, so it can't save secrets. Run sudo cirrusux-setup apply on {mode.gateway}.</span></p>{/if}
    {#if !vault.server}<p class="c-note c-warn"><TriangleAlert /><span>{mode.server} hasn't said what it keeps, so its secrets are missing here.</span></p>{/if}
    {#each groups as g (g.title)}
      <Card title={g.title} subtitle={g.subtitle || undefined}>
        {#if g.secrets.length}
          <ul class="c-list">
            {#each g.secrets as v (`${v.kind}/${v.app ?? v.for}/${v.name}`)}
              {@const d = describe(v)}
              <li>
                <div class="c-item what"><span>{d.title}</span><span>{d.detail}{v.made ? `. Since ${fmtDay(new Date(v.made))}` : ''}</span></div>
                {#if v.lost}<Badge tone="bad">Can't be opened: enter it again</Badge>{/if}
                {#if v.open}<Badge tone="warn">Not encrypted yet: run cirrusux-setup apply</Badge>{/if}
                {#if v.login}<Badge tone={v.shown ? undefined : 'warn'}>{v.shown ? 'Shown' : 'Not shown yet'}</Badge>{/if}
                {#if v.kind === 'app' && v.removed}<Button size="sm" variant="danger" label="Delete…" disabled={!agentCan('vault_forget')} title={needsAgent('vault_forget')} aria-label="Delete what is kept for {v.for ?? v.app}…" onclick={() => confirmForget(v)}>{#snippet icon()}<Trash2 />{/snippet}</Button>{/if}
                {#if d.to}<Button size="sm" variant="ghost" label="Open" aria-label="Open where {d.title} is used" onclick={() => go(d.to!.route, d.to!.sub)}>{#snippet icon()}<ChevronRight />{/snippet}</Button>{/if}
              </li>
            {/each}
          </ul>
        {/if}
        {#if g.title === 'Proton Pass' && copies}<p class="c-note"><Lock /><span>{copies === 1 ? '1 copy' : `${copies} copies`} of your passwords {copies === 1 ? 'is' : 'are'} on {mode.server}, locked to your backup key. CirrusUX doesn't have that key and can't open them.</span></p>{/if}
      </Card>
    {/each}
  {/if}
</div>

<style>
  .what { flex: 1 1 150px; min-width: 0; overflow-wrap: anywhere; }
</style>
