<script lang="ts">
  // The owner's Tailscale login. Only shown on the local address: changing
  // it while signed in through Tailscale could shut the door behind you.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { mode } from '../api.svelte';
  import { toast } from '../state/ui.svelte';
  import { putPerson } from './api';
  let { login, onsaved }: { login: string; onsaved: () => Promise<void> } = $props();
  let value = $derived(login);
  let busy = $state(false);
  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    try {
      await putPerson(mode.user, { tailscale: value.trim() });
      await onsaved();
      toast(value.trim() ? 'Tailscale opens the panel for you now' : 'Tailscale login removed', 'ok');
    } catch (x) {
      toast((x as Error).message, 'warn');
    }
    busy = false;
  }
</script>

<Card title="Your Tailscale login" subtitle="Whoever is signed in to Tailscale with it opens the panel as you, without a password.">
  <form class="c-row" onsubmit={save}>
    <label class="c-field c-grow">Login<input class="c-input mono" bind:value placeholder="you@example.com" autocapitalize="none" autocomplete="off" spellcheck="false" /></label>
    <Button type="submit" disabled={busy || value.trim() === login}>Save login</Button>
  </form>
</Card>

<style>.c-row { align-items: flex-end; }</style>
