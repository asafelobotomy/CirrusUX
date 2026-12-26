<script lang="ts">
  import { onMount } from 'svelte';
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { mode } from '../api.svelte';
  import { agentCan, live } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { store } from '../state/store.svelte';
  import { checkRelease, loadRelease, release } from '../state/release.svelte';
  import { confirmSelfRollback, confirmSelfUpgrade, confirmUpgradeBoth, type Where } from '../state/actionsRelease';
  import { machineState, parseVersion, type Install } from '../release';
  import { fmtAgo } from '../time.svelte';
  import { ExternalLink, HardDrive, RefreshCw, Server, TriangleAlert } from '../icons';

  const built = __CIRRUSUX_VERSION__;
  const ready = $derived(!mode.live || release.loaded);
  const serverJob = $derived(store.jobs.find((j) => j.app === 'cirrusux' && j.state === 'running'));
  const gatewayJob = $derived(release.gateway.job?.state === 'running' ? release.gateway.job : undefined);

  // While a job runs here the gateway may restart, so ask again soon.
  onMount(() => {
    void loadRelease();
    const t = setInterval(() => void loadRelease(), 5000);
    return () => clearInterval(t);
  });

  interface Row { where: Where; name: string; note?: string; inst: Install | null; busy?: string; blocked?: string }

  /** Why the server's buttons are off, if they are. */
  const serverBlocked = $derived.by(() => {
    if (!mode.live) return undefined;
    if (live.install && !agentCan('self_upgrade')) return `${mode.server} is too old to be upgraded from here: run sudo cirrusux-setup upgrade there once`;
    if (power.state !== 'awake') return `${mode.server} is asleep: wake it first`;
    return undefined;
  });
  const gatewayBlocked = $derived(
    mode.live && release.gateway.managed && !release.gateway.canUpgrade ? `${mode.gateway} has no upgrade helper yet: run sudo cirrusux-setup upgrade there once` : undefined,
  );
  const busyText = (action?: string) => (action === 'self-rollback' ? 'Going back…' : action ? 'Upgrading…' : undefined);

  const rows = $derived.by((): Row[] => {
    const server: Row = { where: 'server', name: mode.server, inst: live.install, busy: busyText(serverJob?.action), blocked: serverBlocked };
    if (mode.setup === 'single') return [{ ...server, note: 'The server, which runs the gateway too' }];
    const gateway: Row = { where: 'gateway', name: mode.gateway, note: 'The small machine that is always on', inst: release.gateway, busy: busyText(gatewayJob?.action), blocked: gatewayBlocked };
    return [gateway, { ...server, note: 'The server' }];
  });

  const subtitle = $derived(
    `${release.checked ? `Checked ${fmtAgo(release.checked)}.` : 'Not checked yet.'} ${release.auto ? 'The gateway asks GitHub once a day which release is the latest.' : 'The daily check is off.'} Nothing installs until you confirm.`,
  );
  const offers = $derived(ready && release.latest ? rows.filter((r) => machineState(r.inst, release.latest) === 'offer' && !r.busy) : []);
  const open = $derived(offers.filter((r) => !r.blocked));
  const keeps = $derived([...new Set(offers.map((r) => r.inst?.current).filter(Boolean))].join(' and '));
  // After the gateway's upgrade this page is still the old panel.
  const stale = $derived(mode.live && !!parseVersion(release.current) && !!parseVersion(built) && !built.startsWith(release.current));
  const lastGateway = $derived(release.gateway.job && release.gateway.job.state !== 'running' ? release.gateway.job : undefined);
</script>

<Card title="CirrusUX" {subtitle}>
  {#snippet actions()}
    {#if release.url && release.latest}<a class="c-link notes" href={release.url} target="_blank" rel="noreferrer"><ExternalLink size={14} />Release notes</a>{/if}
    <Button size="sm" disabled={release.checking} onclick={checkRelease}>{#snippet icon()}<RefreshCw />{/snippet}{release.checking ? 'Checking…' : 'Check now'}</Button>
  {/snippet}
  {#if stale}
    <p class="c-note c-warn"><TriangleAlert /><span>The gateway now runs {release.current}, and this page is still {built}. <button class="c-link" onclick={() => location.reload()}>Reload the page</button></span></p>
  {/if}
  {#if release.error}<p class="c-note c-warn"><TriangleAlert />The last check failed: {release.error}</p>{/if}
  {#if offers.length}
    <div class="ready">
      <div class="c-item"><span>{release.latest} is ready to install</span><span>The upgrade checks the release's signature first{keeps ? ` and keeps ${keeps}, so you can go back` : ', and you can go back afterwards'}.</span></div>
      {#if open.length === 2}<Button variant="primary" onclick={() => confirmUpgradeBoth(release.latest)}>Upgrade both…</Button>
      {:else if open.length}<Button variant="primary" onclick={() => confirmSelfUpgrade(open[0].where, release.latest)}>Upgrade {open[0].name}…</Button>{/if}
    </div>
  {/if}
  {#if ready}
    <ul class="c-list">
      {#each rows as r (r.where)}
        {@const st = machineState(r.inst, release.latest)}
        <li>
          <IconTile tone="neutral">{#if r.where === 'gateway'}<Server />{:else}<HardDrive />{/if}</IconTile>
          <div class="c-item">
            <span>{r.name}</span>
            <span>{r.note}{#if r.inst?.current}{' · now on '}<code>{r.inst.current}</code>{/if}</span>
            {#if r.blocked && st !== 'by-hand' && st !== 'no-report'}<span class="c-warn">{r.blocked}.</span>{/if}
          </div>
          <div class="c-end">
            {#if r.busy}<Badge tone="info">{r.busy}</Badge>
            {:else if st === 'no-report'}<span class="faint c-small">No report yet</span>
            {:else if st === 'by-hand'}<span class="faint c-small" title="Update the checkout, make build, then sudo cirrusux-setup apply">Built from source: upgraded by hand</span>
            {:else}
              {#if st === 'offer'}
                {#if open.length === 2}<Button size="sm" variant="ghost" onclick={() => confirmSelfUpgrade(r.where, release.latest)}>Only this one…</Button>{/if}
                <Badge tone="accent">{release.latest} ready</Badge>
              {:else if release.latest}<Badge tone="ok">Up to date</Badge>{/if}
              {#if r.inst?.previous}
                <Button size="sm" variant="ghost" disabled={!!r.blocked} title={r.blocked} onclick={() => confirmSelfRollback(r.where)}>Back to {r.inst.previous}…</Button>
              {/if}
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if lastGateway}
      <p class="c-small" class:c-bad={lastGateway.state === 'failed'} class:muted={lastGateway.state !== 'failed'}>
        {mode.gateway}, {fmtAgo(lastGateway.started)}: {lastGateway.step}{#if lastGateway.error}{' '}({lastGateway.error}){/if}
      </p>
    {/if}
  {/if}
</Card>

<style>
  .notes { display: inline-flex; align-items: center; gap: 6px; align-self: center; margin-right: 6px; }
  .ready { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; padding: 14px 16px; border-radius: var(--radius); background: var(--accent-soft); border: 1px solid color-mix(in oklab, var(--accent) 45%, transparent); }
</style>
