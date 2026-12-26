<script lang="ts">
  // How someone signs in, as small marks: Tailscale, a password, codes.
  import { KeyRound, Network, Smartphone } from '../icons';
  let { tailscale = false, password = false, codes = false }: { tailscale?: boolean; password?: boolean; codes?: boolean } = $props();
</script>

{#if tailscale}<span title="Signs in with Tailscale"><Network size={12} /><i class="sr-only">Signs in with Tailscale</i></span>{/if}
{#if password}<span title="Signs in with a password"><KeyRound size={12} /><i class="sr-only">Signs in with a password</i></span>{/if}
{#if codes}<span title="Gives a two-step code"><Smartphone size={12} /><i class="sr-only">Gives a two-step code</i></span>{/if}

<style>
  span { display: inline-flex; align-items: center; justify-content: center; width: 22px; height: 20px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text-muted); }
</style>
