<script lang="ts">
  // Where an app answers besides its port: over HTTPS on the tailnet, or
  // not on the network at all. The server checks both again.
  import Toggle from '../components/Toggle.svelte';
  import { mode } from '../api.svelte';
  import { tailnetPort, webPorts, type AppOptions } from '../catalogue';
  import { needsAgent, UPDATE_HINT } from '../state/live.svelte';
  import { store } from '../state/store.svelte';

  let { options = $bindable(), app, needed = false }: { options: AppOptions; app: string; needed?: boolean } = $props();

  const net = $derived(store.host?.tailnet);
  const on = $derived(options.tailnet !== undefined);
  const problem = $derived(net ? (net.problem ?? '') : (needsAgent('app_install') ?? UPDATE_HINT));
  const taken = $derived(webPorts(store.installed.filter((a) => a.id !== app)));
</script>

<Toggle
  bind:checked={() => on, (v) => (options.tailnet = v ? tailnetPort(taken) : undefined)}
  disabled={!on && !!problem}
  label="HTTPS address on your tailnet"
  hint={!on && problem ? problem : (needed ? 'This app only works over HTTPS. ' : '') + 'Tailscale gives it a certificate. Only devices on your tailnet can open it.'}
/>
{#if on}
  <div class="c-grid" style:--min="240px">
    <label class="c-field">HTTPS port<input class="c-input mono" type="number" min="1024" max="65535" bind:value={options.tailnet} />
      <small>{net?.name && options.tailnet ? `https://${net.name}:${options.tailnet}` : problem || '1024 to 65535'}</small></label>
  </div>
{/if}
<Toggle
  bind:checked={() => !!options.local, (v) => (options.local = v || undefined)}
  label="Close its port to the network"
  hint={on ? 'Devices then use the HTTPS address only.' : `Only ${mode.server} itself, and apps on the same private network, can then reach it.`}
/>
