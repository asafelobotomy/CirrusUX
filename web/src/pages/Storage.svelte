<script lang="ts">
  // Folder sizes, measured only when asked (it reads every file), and the
  // archive: removed apps, backups taken before updates, system backups.
  // Deleting from it is the only deletion in CirrusUX, in two steps: this
  // page's review of exactly what goes, then typing its name.
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Dialog from '../lib/components/Dialog.svelte';
  import DiskHealth from '../lib/storage/DiskHealth.svelte';
  import { childName, isDeleted, sameDiskAs } from '../lib/storage/roots';
  import Meter from '../lib/components/Meter.svelte';
  import JobList from '../lib/store/JobList.svelte';
  import { has, mode } from '../lib/api.svelte';
  import { countWords } from '../lib/git/people';
  import { toSub } from '../lib/files/files';
  import { go } from '../lib/state/ui.svelte';
  import { agentCan, needsAgent } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { store, type ArchiveEntry } from '../lib/state/store.svelte';
  import { confirmArchiveDelete, measureStorage } from '../lib/state/actions';
  import { fmtAgo, fmtDay, fmtDayTime } from '../lib/time.svelte';
  import { Folder, Info, RefreshCw, Trash2 } from '../lib/icons';
  import { appName } from '../lib/apps';
  import { fmtBytes } from '../lib/format';
  const size = (b: number) => fmtBytes(b, true);

  const s = $derived(store.storage);
  const jobs = $derived(store.jobs.filter((j) => j.app === 'storage'));
  const busy = $derived(jobs.some((j) => j.state === 'running'));
  const canAct = $derived(!mode.live || power.state === 'awake');
  const archiveTotal = $derived(s?.archive.reduce((n, e) => n + e.bytes, 0) ?? 0);

  function what(e: ArchiveEntry): string {
    if (e.kind === 'pre-update') return `${appName(e.app ?? '')}'s settings before its update from ${e.tag}`;
    if (e.kind === 'removed-app') return `${appName(e.app ?? '')}'s folder from when it was removed`;
    return 'A system backup';
  }

  // Two folders on one disk have the same free space, which counts once.
  const disks = $derived([...new Map((s?.roots ?? []).filter((r) => r.diskSize).map((r) => [`${r.diskSize}/${r.diskFree}`, r])).values()]);
  const title = $derived(!s ? 'Storage' : disks.length ? `${fmtBytes(disks.reduce((n, d) => n + d.diskFree, 0))} free ${disks.length === 1 ? 'on its disk' : `across ${countWords(disks.length, 'disk').toLowerCase()}`}` : 'Storage');

  const shared = $derived(sameDiskAs(s?.roots ?? []));

  let reviewing = $state<ArchiveEntry | null>(null);
  let reviewOpen = $state(false);
  $effect(() => {
    reviewOpen = !!reviewing;
  });
  $effect(() => {
    if (!reviewOpen) reviewing = null;
  });
  const kindLabel = { 'removed-app': 'Removed app', 'pre-update': 'Before an update', backup: 'System backup' };
  const where = (e: ArchiveEntry) => (e.kind === 'backup' ? 'the backups folder' : 'the archive folder');
</script>

<div class="c-page">
  <PageHead {title} lede={s ? `Measured ${fmtAgo(s.measured)}.` : 'Not measured yet.'}>
    {#snippet actions()}
      {#if has('files')}<Button variant="primary" onclick={() => go('file-manager')}>{#snippet icon()}<Folder />{/snippet}File manager</Button>{/if}
      <Button disabled={!canAct || busy || !agentCan('storage_scan')} title={needsAgent('storage_scan') ?? (canAct ? undefined : `Wake ${mode.server} first`)} onclick={measureStorage}>{#snippet icon()}<RefreshCw />{/snippet}{busy ? 'Measuring…' : 'Measure now'}</Button>
    {/snippet}
  </PageHead>

  {#if jobs.length}<Card title={busy ? 'Working' : 'Recent'}><JobList app="storage" /></Card>{/if}
  {#if !s && !canAct}<NeedsServer what="Sizes are" />{/if}

  {#each s?.roots ?? [] as r, i (r.path)}
    {@const max = Math.max(1, ...r.children.map((c) => c.bytes))}
    <Card>
      <div class="c-between top">
        <div class="c-item"><h2>{r.label}</h2><span><code>{r.path}</code>{#if has('files')}{' · '}<a href="#/file-manager/{toSub(r.path)}">Browse</a>{/if}</span></div>
        <div class="free">{#if shared[i]}<strong>{size(r.bytes)}</strong><span>On the same disk as {shared[i]}</span>{:else if r.diskSize}<strong>{size(r.diskFree)} free</strong><span>{size(r.diskSize - r.diskFree)} of {size(r.diskSize)} used</span>{:else}<strong>{size(r.bytes)}</strong>{/if}</div>
      </div>
      {#if r.diskSize && !shared[i]}<Meter value={r.diskSize - r.diskFree} max={r.diskSize} label="{r.label}: disk used" tone={r.diskFree / r.diskSize < 0.1 ? 'warn' : 'accent'} />{/if}
      <ul class="kids">
        {#each r.children as c}{@const name = childName(c.name)}<li><span class="c-trim" title={name}>{#if isDeleted(c.name) && has('files')}<a href="#/file-manager/~deleted">{name}</a>{:else}{name}{/if}</span><Meter value={c.bytes} {max} label={name} /><span class="mono v">{size(c.bytes)}</span></li>{/each}
      </ul>
    </Card>
  {/each}

  <DiskHealth />

  {#if s}
    <Card title="Archive" subtitle="{s.archive.length === 1 ? '1 item' : `${s.archive.length} items`}, {size(archiveTotal)}. Kept until you delete them." info="What CirrusUX set aside instead of deleting: removed apps' folders, and settings from before an update.">
      {#if s.archive.length}
        <div class="c-scroll"><table class="c-table" style:--min-table="660px">
          <thead><tr><th scope="col">Item</th><th scope="col">Why</th><th scope="col">Size</th><th scope="col">Since</th><th scope="col"><span class="sr-only">What to do</span></th></tr></thead>
          <tbody>{#each s.archive as e (e.name)}
            <tr>
              <th scope="row"><span class="c-item"><span>{what(e)}</span><code>{e.name}</code></span></th>
              <td><Badge>{kindLabel[e.kind]}</Badge></td><td class="mono nw">{size(e.bytes)}</td><td class="nw">{fmtDay(e.modified)}</td>
              <td class="r"><Button size="sm" variant="danger" label="Delete…" disabled={!canAct || busy || !agentCan('archive_delete')} title={needsAgent('archive_delete')} aria-label="Delete {what(e)}…" onclick={() => (reviewing = e)}>{#snippet icon()}<Trash2 />{/snippet}</Button></td>
            </tr>
          {/each}</tbody>
        </table></div>
      {:else}<p class="muted">The archive is empty.</p>{/if}
      <p class="c-note"><Info />CirrusUX deletes only old system backups by itself.</p>
    </Card>
  {/if}
</div>

<Dialog bind:open={reviewOpen} label="Check what is deleted">
  {#if reviewing}
    <h2>Delete {what(reviewing)}?</h2>
    <p class="muted step">Step 1 of 2: check the details.</p>
    <dl class="review">
      <dt>Name</dt><dd class="mono">{reviewing.name}</dd>
      <dt>Where</dt><dd>{where(reviewing)}</dd>
      <dt>Size</dt><dd class="num">{size(reviewing.bytes)}</dd>
      <dt>From</dt><dd>{fmtDayTime(reviewing.modified)}</dd>
    </dl>
    <p class="warn">This can't be undone.{reviewing.kind === 'pre-update' ? ` You won't be able to go back to ${reviewing.tag} with these settings.` : ''}</p>
    <div class="row">
      <Button variant="ghost" onclick={() => (reviewOpen = false)}>Cancel</Button>
      <Button variant="danger" onclick={() => { const e = reviewing!; reviewOpen = false; confirmArchiveDelete(e, what(e)); }}>Continue</Button>
    </div>
  {/if}
</Dialog>

<style>
  .top { align-items: flex-end; }
  h2 { font-size: 1.067rem; }
  .free { display: flex; flex-direction: column; align-items: flex-end; gap: 2px; text-align: right; }
  .free strong { font-size: 1.334rem; letter-spacing: -0.015em; }
  .free span { font-size: 0.867rem; color: var(--text-muted); }
  .kids { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 13px; font-size: 0.9rem; }
  .kids li { display: grid; grid-template-columns: minmax(0, 150px) 1fr 76px; gap: 16px; align-items: center; }
  .v { text-align: right; font-size: 0.834rem; color: var(--text-muted); }
  .nw { white-space: nowrap; }
  th code { font-weight: 400; }
  .step { margin-top: 4px; font-size: 0.88rem; }
  .review { display: grid; grid-template-columns: auto 1fr; gap: 6px 14px; margin: var(--space-4) 0; font-size: 0.9rem; }
  .review dt { color: var(--text-faint); }
  .review dd { margin: 0; overflow-wrap: anywhere; }
  .warn { color: var(--warn); font-size: 0.9rem; }
  .row { display: flex; justify-content: flex-end; gap: var(--space-2); margin-top: var(--space-5); }
  @media (max-width: 639px) { .kids li { grid-template-columns: minmax(0, 100px) 1fr 66px; gap: 10px; } .free { align-items: flex-start; text-align: left; } }
</style>
