<script lang="ts">
  // The sign-in step. CirrusUX has one user for now, its owner, so this is
  // only their own way in: Tailscale, a password and two-step codes.
  import Head from './Head.svelte';
  import TailscaleSignin from './TailscaleSignin.svelte';
  import OwnSignIn from '../../lib/people/OwnSignIn.svelte';
  import { loadPeople } from '../../lib/people/api';
  import { wizard } from '../../lib/setup/wizard.svelte';
  import { mode } from '../../lib/api.svelte';

  let without = $state(false);
  let header = $state(false);
  const ts = $derived(wizard.view!.tailscale);
  // A reverse proxy that signs people in has no use for Tailscale.
  const signin = $derived(!without && !ts.on && ts.state !== 'done' && !header);

  $effect(() => {
    loadPeople().then((i) => (header = i.auth === 'header'), () => undefined);
  });
</script>

{#if signin}
  <Head title="How will you sign in?" lede="First, connect to Tailscale. That is how you reach the panel from anywhere." />
  <TailscaleSignin onskip={() => (without = true)} />
{:else}
  <Head title="How will you sign in?" lede="CirrusUX is for one person: you, the owner of {mode.server}. Each part here is saved straight away, because a code has to be checked before it counts." />
  <OwnSignIn />
  <p class="c-small muted">Logging in to {mode.server} itself, for SSH and file transfer, is separate from the panel. That is on the Accounts page.</p>
{/if}
