<script lang="ts">
  import { onMount, type Component } from 'svelte';
  import * as Icons from '../lib/icons';
  import PageHead from '../lib/components/PageHead.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import Card from '../lib/components/Card.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import JobList from '../lib/store/JobList.svelte';
  import ReleaseCard from '../lib/release/ReleaseCard.svelte';
  import { has, mode } from '../lib/api.svelte';
  import { agentCan, live, needsAgent } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { checkOS, confirmOSUpgrade, confirmUpdate } from '../lib/state/actions';
  import { checkUpdates, findApp, installedApp, loadCatalogue, loadUpdates, runningJob, store } from '../lib/state/store.svelte';
  import { needsMessage, sourceLabel } from '../lib/catalogue';
  import { fmtAgo, fmtDayTime } from '../lib/time.svelte';
  import { countWords } from '../lib/git/people';
  import { release } from '../lib/state/release.svelte';
  import { isNewer } from '../lib/release';
  import { History, RefreshCw, TriangleAlert } from '../lib/icons';

  let checking = $state(false);
  onMount(() => {
    void loadCatalogue();
    void loadUpdates();
  });

  async function check() {
    checking = true;
    await checkUpdates();
    checking = false;
  }

  const rows = $derived(
    store.installed.map((a) => ({ a, u: store.updates.apps.find((u) => u.app === a.id && u.current === a.tag) })),
  );
  const waiting = $derived(rows.filter((r) => r.u?.latest).length);
  const updateJobs = $derived(store.jobs.filter((j) => j.action === 'update' || j.action.startsWith('os-') || j.action.startsWith('self-')));
  const osJob = $derived(store.jobs.find((j) => j.app === 'os' && j.state === 'running'));
  const security = $derived(store.os?.packages.filter((p) => p.security).length ?? 0);
  // Updates need the server awake; checking doesn't.
  const canAct = $derived(!mode.live || power.state === 'awake');
  const selfReady = $derived(!!release.latest && [live.install, mode.setup === 'split' ? release.gateway : null].some((i) => i?.managed && isNewer(release.latest, i.current ?? '')));
  const ready = $derived((selfReady ? 1 : 0) + waiting + (store.os?.packages.length ? 1 : 0));
  const checkedAny = $derived(!!(release.checked || store.updates.checked || store.os));
  const title = $derived(updateJobs.some((j) => j.state === 'running') ? 'Updating now' : ready ? countWords(ready, 'update is ready', 'updates are ready') : checkedAny ? 'Everything checked is up to date' : 'Nothing checked yet');
  const canApp = $derived(canAct && agentCan('app_update'));
</script>

<div class="c-page">
  <PageHead {title}>Only finished releases are offered: never betas, never <code>:latest</code>.</PageHead>

  {#if updateJobs.length}
    <Card title={updateJobs.some((j) => j.state === 'running') ? 'In progress' : 'Recent updates'}><JobList /></Card>
  {/if}

  <ReleaseCard />

  {#if has('apps')}
    <Card title="Apps" subtitle="{store.updates.checked ? `Checked ${fmtAgo(store.updates.checked)}.` : 'Not checked yet.'} Checking asks the registries from the gateway, so a sleeping server isn't woken.">
      {#snippet actions()}
        <Button size="sm" disabled={checking || !store.installed.length} onclick={check}>{#snippet icon()}<RefreshCw />{/snippet}{checking ? 'Checking…' : 'Check now'}</Button>
      {/snippet}
      {#if !store.installed.length}
        <p class="muted">No apps from CirrusStore yet.</p>
      {:else}
        <ul class="c-list">
          {#each rows as { a, u } (a.id)}
            {@const cat = installedApp(a.id)}
            {@const next = u?.definition && u.source ? findApp(a.id, u.source) : undefined}
            {@const Icon = (cat && (Icons as unknown as Record<string, Component>)[cat.icon]) || Icons.Package}
            <li>
              <IconTile color={cat?.color} tone="neutral"><Icon /></IconTile>
              <div class="c-item"><span>{a.name}</span><span><code>{a.tag}</code></span></div>
              <div class="c-end">
                {#if runningJob(a.id)}<Badge tone="info">Updating…</Badge>
                {:else if u?.needsVersion}<span title={needsMessage(u.needsVersion)}><Badge tone="warn">Needs CirrusUX {u.needsVersion}</Badge></span>
                {:else if u?.error}<span class="c-bad c-small" title={u.error}>Couldn't check</span>
                {:else if u?.definition && u.latest}
                  <span title="A newer definition, signed by {sourceLabel(u.source)}: settings, ports or version"><Badge tone="accent">{u.latest === a.tag ? 'New definition' : `${u.latest} ready`} · {sourceLabel(u.source)}</Badge></span>
                  <Button size="sm" disabled={!canApp || !next} title={needsAgent('app_update')} onclick={() => next && confirmUpdate(next, a.tag, u.latest!, u.digest!, false, { source: u.source! })}>Update…</Button>
                {:else if u?.latest}
                  <Badge tone="accent">{u.latest} ready</Badge>
                  <Button size="sm" disabled={!canApp || !cat} title={needsAgent('app_update')} onclick={() => cat && confirmUpdate(cat, a.tag, u.latest!, u.digest!)}>Update…</Button>
                {:else if u}<Badge tone="ok">Up to date</Badge>{/if}
                {#if a.previousTag && a.previousDigest && cat && !runningJob(a.id)}
                  <Button size="sm" variant="ghost" disabled={!canApp} title={needsAgent('app_update')} onclick={() => confirmUpdate(cat, a.tag, a.previousTag!, a.previousDigest!, true)}>Back to {a.previousTag}…</Button>
                {/if}
              </div>
            </li>
          {/each}
        </ul>
        {#if !canAct}<p class="muted c-small">{mode.server} is asleep. Checking works; updating needs it awake.</p>{/if}
        <p class="c-note"><History />An update backs up the app's settings first. If the new version doesn't answer, the old one and its settings come back by themselves.</p>
      {/if}
    </Card>
  {/if}

  {#if has('os')}
    <Card title="Operating system" subtitle={store.os ? `Checked ${fmtAgo(store.os.checked)} (${fmtDayTime(store.os.checked)}).` : 'Not checked yet. Nothing is checked or installed unless you ask.'}>
      {#snippet actions()}
        <Button size="sm" disabled={!canAct || !!osJob || !agentCan('os_check')} title={needsAgent('os_check')} onclick={checkOS}>{#snippet icon()}<RefreshCw />{/snippet}{osJob?.action === 'os-check' ? 'Checking…' : 'Check now'}</Button>
      {/snippet}
      {#if store.os}
        {#if store.os.rebootRequired}<p class="c-note c-warn"><TriangleAlert />A restart is needed to finish the last upgrade. Restart {mode.server} when it suits you.</p>{/if}
        {#if store.os.packages.length}
          <div class="c-between">
            <p><strong>{countWords(store.os.packages.length, 'package update is', 'package updates are')} waiting</strong>{#if security}, {security} for security{/if}.</p>
            <Button disabled={!canAct || !!osJob || !agentCan('os_upgrade')} title={needsAgent('os_upgrade')} onclick={() => confirmOSUpgrade(store.os!.packages.length)}>Install them…</Button>
          </div>
          <details>
            <summary>Show the packages</summary>
            <ul class="pkgs">
              {#each store.os.packages as p}
                <li><span>{p.name}{#if p.security}{' '}<Badge tone="warn">Security</Badge>{/if}</span><span class="muted"><code>{p.from}</code> to <code>{p.to}</code></span></li>
              {/each}
            </ul>
          </details>
        {:else}
          <p>The system is up to date.</p>
        {/if}
        {#if store.os.upgraded}<p class="faint c-small">Last upgrade {fmtAgo(store.os.upgraded)}: {store.os.upgradedCount} package{store.os.upgradedCount === 1 ? '' : 's'}.</p>{/if}
      {/if}
    </Card>
  {/if}
</div>

<style>
  summary { cursor: pointer; color: var(--text-muted); font-size: 0.867rem; }
  .pkgs { list-style: none; margin: 10px 0 0; padding: 0; display: flex; flex-direction: column; gap: 6px; font-size: 0.867rem; max-height: 280px; overflow: auto; }
  .pkgs li { display: flex; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
</style>
