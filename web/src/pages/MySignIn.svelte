<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Button from '../lib/components/Button.svelte';
  import OwnSignIn from '../lib/people/OwnSignIn.svelte';
  import { mode, signOut } from '../lib/api.svelte';
  import { LogOut } from '../lib/icons';
  import type { MySignIn } from '../lib/people/api';
  let my = $state<MySignIn | null>(null);
  const lede = $derived.by(() => {
    if (!my?.account || !my.passwords) return `You're signed in as ${mode.name || mode.user || 'yourself'}.`;
    if (my.tailscale && !my.password) return "You sign in with Tailscale. Add a password too, so an outage can't lock you out.";
    if (!my.twoStep) return 'You sign in with a password. Add codes for better protection.';
    return my.tailscale ? 'You sign in with Tailscale, or a password and a code.' : 'You sign in with a password and a code.';
  });
</script>

<div class="c-page">
  <PageHead title="Your sign-in" {lede}>
    {#snippet actions()}{#if mode.local}<Button onclick={signOut}>{#snippet icon()}<LogOut />{/snippet}Sign out</Button>{/if}{/snippet}
  </PageHead>
  <OwnSignIn onready={(m) => (my = m)} />
</div>
