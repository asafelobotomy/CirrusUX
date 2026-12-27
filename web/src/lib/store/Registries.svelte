<script lang="ts">
  // Root's sign-ins for private images. They are added on the server, never
  // from the panel, and their tokens never leave it.
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { mode } from '../api.svelte';
  import { Info, Lock } from '../icons';
  import { store } from '../state/store.svelte';
  import { fmtAgo } from '../time.svelte';

  const list = $derived(store.host?.registries ?? []);
</script>

{#if list.length || store.host?.ownApps}
  <Card title="Private images" subtitle="Registries {mode.server} can sign in to." info="The token stays on the server, encrypted. It is only used for the images it was added for.">
    {#if !list.length}
      <p class="muted">Public images only.</p>
    {:else}
      <ul class="c-list">
        {#each list as r (r.image)}
          <li>
            <IconTile tone="neutral"><Lock /></IconTile>
            <div class="c-item">
              <span>{r.image}</span>
              <span>As {r.user} · added {fmtAgo(new Date(r.added))}</span>
              {#if r.problem}<span class="c-bad">The registry refused it. Its token may have expired: add a new one.</span>{/if}
            </div>
            <Badge tone={r.problem ? 'bad' : 'ok'}>{r.problem ? 'Refused' : 'Signed in'}</Badge>
          </li>
        {/each}
      </ul>
    {/if}
    <p class="c-note"><Info /><span>Add one on {mode.server}: <code>sudo cirrusux-helper registry add ghcr.io/owner/app USER</code></span></p>
  </Card>
{/if}
