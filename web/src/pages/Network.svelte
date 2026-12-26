<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import NetSettings from '../lib/access/NetSettings.svelte';
  import StatusDot from '../lib/components/StatusDot.svelte';
  import { live } from '../lib/state/live.svelte';
  import { mode } from '../lib/api.svelte';
  import { fmtDayTime } from '../lib/time.svelte';
  import { power } from '../lib/state/power.svelte';
  import { Lock } from '../lib/icons';

  const net = $derived(live.network);
  const trial = $derived(live.netEdit?.pending);
  const kinds: Record<string, string> = { ethernet: 'Wired', wifi: 'Wi-Fi', tailscale: 'Tailscale', bridge: 'Bridge', vpn: 'VPN', loopback: 'This machine only', virtual: 'Virtual' };
  const order = ['ethernet', 'wifi', 'tailscale', 'vpn', 'bridge', 'virtual', 'loopback'];
  const ifaces = $derived(net ? [...net.interfaces].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind)) : []);
  const speed = (m?: number) => (!m ? '' : m >= 1000 ? ` · ${m / 1000} Gb/s` : ` · ${m} Mb/s`);
  const stub = (d: string) => d === '127.0.0.53' || d === '127.0.0.1';
  const states: Record<string, string> = { up: 'Up', down: 'Down', unknown: 'Up' };
  const title = $derived(
    !net ? 'No network details yet' : power.state !== 'awake' && mode.live ? `${mode.server} is offline for now` : trial ? 'Connected, with one change on trial' : net.gateway ? 'Connected' : 'No way out to the internet',
  );
</script>

<div class="c-page">
  <PageHead {title} lede={live.netEdit ? "Network changes are tried for two minutes and go back by themselves unless you keep them, so a mistake can't lock you out." : `How ${mode.server} is connected. This page only reads.`} />

  {#if !net}
    <Card><p class="muted">Update CirrusUX on {mode.server} to see its network here.</p></Card>
  {:else}
    <div class="c-grid" style="--min: 220px">
      <Card><div class="fact"><h2 class="c-eyebrow">Name</h2><strong>{net.hostname}</strong>
        <span>{#if net.tailscale?.length}On the tailnet as <code>{net.tailscale.join(', ')}</code>{:else}Not on a tailnet{/if}</span></div></Card>
      <Card><div class="fact"><h2 class="c-eyebrow">Gateway</h2><strong>{net.gateway || 'None'}</strong>
        <span>{#if net.gateway}Through <code>{net.gatewayIface}</code>{:else}No IPv4 default route{/if}</span></div></Card>
      <Card><div class="fact"><h2 class="c-eyebrow">DNS</h2><strong>{net.dns.join(', ') || 'None'}</strong>
        <span>{trial?.kind === 'dns' ? 'On trial' : net.dns.some(stub) ? 'A resolver on the server answers and forwards' : net.dns.length ? 'Set on the server' : 'No name servers in /etc/resolv.conf'}{net.search?.length ? ` · searches ${net.search.join(', ')}` : ''}</span></div></Card>
    </div>
  {/if}

  <NetSettings />

  {#if net}
    <Card title="Interfaces" subtitle={net.hidden ? `${net.hidden} container link${net.hidden === 1 ? ' is' : 's are'} left out.` : undefined}>
      <div class="c-scroll"><table class="c-table" style="--min-table: 640px">
        <thead><tr><th scope="col">Interface</th><th scope="col">Kind</th><th scope="col">State</th><th scope="col">Addresses</th><th scope="col">Hardware</th></tr></thead>
        <tbody>
          {#each ifaces as f (f.name)}
            <tr>
              <th scope="row"><code>{f.name}</code></th>
              <td class="nw">{kinds[f.kind] ?? f.kind}</td>
              <td class="nw"><span class="st"><StatusDot tone={f.state === 'down' ? 'bad' : f.state ? 'ok' : 'neutral'} />{states[f.state] ?? (f.state || 'Not known')}{speed(f.mbps)}</span></td>
              <td>{#each f.addrs as a}<code class="addr">{a}</code>{:else}None{/each}</td>
              <td title="MTU {f.mtu}"><code>{f.mac ?? ''}</code></td>
            </tr>
          {/each}
        </tbody>
      </table></div>
    </Card>
  {/if}

  <p class="c-note"><Lock /><span>Addresses and Wake-on-LAN are set on the server itself, because a wrong address can't undo itself from here (<code>NET_*</code> in host.env, then <code>sudo cirrusux-setup apply network</code>).
    {#if !live.netEdit}To change DNS and Tailscale from here, set <code>NETWORK_EDIT=yes</code> in <code>/etc/cirrusux/helper.env</code>.{/if}
    {#if power.lastSnapshot}Last report {fmtDayTime(power.lastSnapshot)}.{/if}</span></p>
</div>

<style>
  .fact { display: flex; flex-direction: column; gap: 6px; }
  .fact strong { font-family: var(--font-mono); font-size: 1.134rem; font-weight: 500; overflow-wrap: anywhere; }
  .fact span { font-size: 0.867rem; color: var(--text-muted); }
  .st { display: inline-flex; align-items: center; gap: 8px; }
  .nw { white-space: nowrap; }
  .addr { display: block; }
</style>
