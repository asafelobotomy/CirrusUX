<script lang="ts">
  import Card from '../components/Card.svelte';
  import IconTile from '../components/IconTile.svelte';
  import Button from '../components/Button.svelte';
  import Toggle from '../components/Toggle.svelte';
  import { confirmDNS, confirmTailscale, keepNetChange, undoNetChange } from '../state/actions';
  import { agentCan, live, needsAgent } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { mode } from '../api.svelte';
  import { CalendarClock, Undo2 } from '../icons';

  const ne = $derived(live.netEdit);
  const asleep = $derived(mode.live && power.state !== 'awake');
  const waiting = $derived(!!ne?.pending);

  let servers = $state('');
  let search = $state('');
  let ts = $state({ dns: true, routes: false });
  // Start the fields from what the server reports, until the person edits them.
  let touched = $state(false);
  $effect(() => {
    if (!ne || touched) return;
    servers = ne.dns.join(', ');
    search = ne.search.join(', ');
    if (ne.tailscale) ts = { dns: ne.tailscale.acceptDns, routes: ne.tailscale.acceptRoutes };
  });
  // Flipping a switch counts as editing too, so a refresh doesn't undo it.
  $effect(() => {
    if (ne?.tailscale && (ts.dns !== ne.tailscale.acceptDns || ts.routes !== ne.tailscale.acceptRoutes)) touched = true;
  });

  const list = (s: string) => s.split(/[\s,]+/).filter(Boolean);
  const dnsArg = $derived(list(servers).join(',') || '-');
  const searchArg = $derived(list(search).join(',') || '-');
  const dnsProblem = $derived.by(() => {
    const l = list(servers);
    if (l.length > 3) return 'At most 3 servers.';
    for (const s of l) {
      if (/^(127\.|0\.0\.0\.0|22[4-9]\.|23\d\.)/.test(s) || /^::1?$/.test(s) || s.includes('%')) return `${s} can't be a DNS server here.`;
      if (!/^[0-9a-f.:]+$/i.test(s)) return `${s} isn't an IP address.`;
    }
    return null;
  });
  const searchProblem = $derived(list(search).length > 6 ? 'At most 6 search domains.' : list(search).some((d) => !/^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$/.test(d)) ? 'A search domain looks wrong.' : null);
  const dnsChanged = $derived(!!ne && (dnsArg !== (ne.dns.join(',') || '-') || searchArg !== (ne.search.join(',') || '-')));
  const tsChanged = $derived(!!ne?.tailscale && (ts.dns !== ne.tailscale.acceptDns || ts.routes !== ne.tailscale.acceptRoutes));

  // A second counter for the waiting change.
  let tick = $state(Date.now());
  $effect(() => {
    if (!waiting) return;
    const t = setInterval(() => (tick = Date.now()), 1000);
    return () => clearInterval(t);
  });
  const left = $derived(ne?.pending ? Math.max(0, Math.round((Date.parse(ne.pending.deadline) - tick) / 1000)) : 0);
</script>

{#if ne?.pending}
  <Card tone="warn">
    <div class="c-row" role="status">
      <IconTile tone="warn"><CalendarClock /></IconTile>
      <div class="c-item">
        <span>{ne.pending.what} on trial{left > 0 ? `: ${left >= 60 ? `${Math.floor(left / 60)} min ` : ''}${left % 60} s left` : ', and being undone'}</span>
        <span>If this page still loads, the change works. Keep it, or it goes back by itself.</span>
      </div>
      <div class="c-end">
        <Button variant="primary" disabled={left <= 0} onclick={keepNetChange}>Keep the change</Button>
        <Button onclick={undoNetChange}>{#snippet icon()}<Undo2 />{/snippet}Undo now</Button>
      </div>
    </div>
  </Card>
{/if}

{#if ne}
  <div class="c-grid" style="--min: 340px">
    <Card title="DNS" subtitle={ne.resolved ? 'Up to 3 servers, IPv4 or IPv6.' : undefined}>
      {#if !ne.resolved}
        <p class="muted">DNS here isn't managed by systemd-resolved, so it can't be changed from the panel.</p>
      {:else}
        <div class="two">
          <label class="c-field">Servers
            <input class="c-input mono" bind:value={servers} oninput={() => (touched = true)} placeholder="192.0.2.53" spellcheck="false" autocomplete="off" />
          </label>
          <label class="c-field">Search domains (optional)
            <input class="c-input mono" bind:value={search} oninput={() => (touched = true)} placeholder="lan" spellcheck="false" autocomplete="off" />
          </label>
        </div>
        {#if dnsProblem || searchProblem}<p class="c-warn c-small">{dnsProblem ?? searchProblem}</p>{/if}
        <div class="c-row">
          <Button variant={waiting ? 'secondary' : 'primary'} title={needsAgent('net_dns_set')}
            disabled={asleep || waiting || !!dnsProblem || !!searchProblem || !dnsChanged || !agentCan('net_dns_set')}
            onclick={() => confirmDNS(dnsArg, searchArg)}>Try it for 2 minutes…</Button>
          {#if ne.dns.length || ne.search.length}
            <Button variant="ghost" title={needsAgent('net_dns_set')} disabled={asleep || waiting || !agentCan('net_dns_set')} onclick={() => { touched = false; confirmDNS('-', '-'); }}>Use the system's own…</Button>
          {/if}
        </div>
      {/if}
    </Card>

    {#if ne.tailscale}
      <Card title="Tailscale" subtitle="How {mode.server} uses your tailnet.">
        <Toggle bind:checked={ts.dns} label="Use DNS from the tailnet" hint="Names of your other devices work." />
        <Toggle bind:checked={ts.routes} label="Accept subnet routes" hint="Reach networks other devices share. Turn off if it clashes with this network." />
        <div>
          <Button title={needsAgent('net_tailscale_set')} disabled={asleep || waiting || !tsChanged || !agentCan('net_tailscale_set')}
            onclick={() => confirmTailscale(ts.dns, ts.routes)}>Try it for 2 minutes…</Button>
        </div>
      </Card>
    {/if}
  </div>
{/if}

<style>
  .two { display: grid; grid-template-columns: 1.3fr 1fr; gap: 12px; }
  @media (max-width: 639px) { .two { grid-template-columns: minmax(0, 1fr); } }
</style>
