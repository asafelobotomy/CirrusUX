<script lang="ts">
  import Head from './Head.svelte';
  import TailscaleSignin from './TailscaleSignin.svelte';
  import { wizard } from '../../lib/setup/wizard.svelte';

  let without = $state(false);
  const signin = $derived(!without && !wizard.view!.tailscale.on && wizard.view!.tailscale.state !== 'done');
</script>

{#if signin}
  <Head title="Who else is this for?" lede="First, connect to Tailscale. That is how people sign in from anywhere." />
  <TailscaleSignin onskip={() => (without = true)} />
{:else}
  <Head title="Who else is this for?" lede="Give each person an account of their own. Skip this if it's only you." />
{/if}
