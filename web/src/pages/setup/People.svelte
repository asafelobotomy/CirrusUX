<script lang="ts">
  // The sign-in step. CirrusUX has one user for now, its owner, so this is
  // only their own way in: Tailscale, a password and two-step codes.
  import Head from './Head.svelte';
  import TailscaleSignin from './TailscaleSignin.svelte';
  import OwnSignIn from '../../lib/people/OwnSignIn.svelte';
  import { loadPeople } from '../../lib/people/api';
  import { wizard } from '../../lib/setup/wizard.svelte';
  import { mode } from '../../lib/api.svelte';

  // Kept, because making the owner's account loads the panel again.
  const SKIPPED = 'cirrus.setup.noTailscale';
  let without = $state(sessionStorage.getItem(SKIPPED) === '1');
  let header = $state(false);
  const ts = $derived(wizard.view!.tailscale);
  // A reverse proxy that signs people in has no use for Tailscale.
  const signin = $derived(!without && !ts.on && ts.state !== 'done' && !header);

  function skip() {
    without = true;
    sessionStorage.setItem(SKIPPED, '1');
  }

  $effect(() => {
    loadPeople().then((i) => (header = i.auth === 'header'), () => undefined);
  });
</script>

{#if signin}
  <Head title="How will you sign in?" lede="First, connect to Tailscale. That is how you reach the panel from anywhere." />
  <TailscaleSignin onskip={skip} />
{:else}
  <Head title="How will you sign in?" lede="CirrusUX is for one person: you, the owner of {mode.server}. Each part here is saved straight away, because a code has to be checked before it counts." />
  <OwnSignIn />
  {#if without && !ts.on}<button class="c-link" onclick={() => (without = false)}>Connect to Tailscale after all</button>{/if}
  <p class="c-small muted">Logging in to {mode.server} itself, for SSH and file transfer, is separate from the panel. That is on the Accounts page.</p>
{/if}

<style>.c-link { align-self: flex-start; }</style>
