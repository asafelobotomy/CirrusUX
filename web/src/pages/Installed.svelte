<script lang="ts">
  // Every app, with the container behind it, and what else runs here.
  import { onMount } from 'svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import Menu, { type MenuItem } from '../lib/components/Menu.svelte';
  import StatusDot from '../lib/components/StatusDot.svelte';
  import JobList from '../lib/store/JobList.svelte';
  import * as Icons from '../lib/icons';
  import { can, has } from '../lib/api.svelte';
  import { ownerOf, tilesFor, type AppTile } from '../lib/apps';
  import { sourceNote } from '../lib/catalogue';
  import { fmtBytes } from '../lib/format';
  import { countWords } from '../lib/git/people';
  import { appState, appUrl, openApp } from '../lib/installed/open';
  import { confirmContainer, confirmRemove, confirmUpdate } from '../lib/state/actions';
  import { appSub } from '../lib/state/cirrusstore.svelte';
  import { agentCan, live, needsAgent } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { checkUpdates, findApp, installedApp, loadCatalogue, loadUpdates, pendingUpdates, runningJob, store } from '../lib/state/store.svelte';
  import { go } from '../lib/state/ui.svelte';
  import { clock, fmtAgo, fmtDuration, fmtTime } from '../lib/time.svelte';

  onMount(() => {
    void loadCatalogue();
    void loadUpdates();
  });
  let checking = $state(false);
  async function check(): Promise<void> {
    checking = true;
    await checkUpdates();
    checking = false;
  }

  const awake = $derived(power.state === 'awake');
  const tiles = $derived(tilesFor(live.containers, store.installed, store.catalogue));
  const box = (id: string) => live.containers.find((c) => c.name === id);
  const others = $derived(live.containers.filter((c) => !tiles.some((t) => t.id === c.name) && !ownerOf(c.name, store.installed)));
  const up = $derived(tiles.filter((t) => ['ok', 'warn'].includes(appState(t.id).tone)).length);
  const down = $derived(tiles.filter((t) => appState(t.id).tone === 'bad'));
  const memMb = $derived(live.containers.reduce((n, c) => n + c.memMb, 0));
  const memOf = (id: string) => live.containers.filter((c) => c.name === id || ownerOf(c.name, store.installed)?.id === id).reduce((n, c) => n + c.memMb, 0);
  const waiting = $derived(pendingUpdates());
  const jobs = $derived(store.jobs.some((j) => j.state === 'running' && ['install', 'remove', 'update', 'configure', 'password'].includes(j.action)));
  const title = $derived(
    !tiles.length ? 'No apps yet' : !awake ? `${countWords(tiles.length, 'app')}, waiting for a wake`
      : down.length ? `${down.length === 1 ? `${down[0].name} isn't` : `${countWords(down.length, 'app')} aren't`} running` : `${countWords(up, 'app is', 'apps are')} running`,
  );

  function menu(t: AppTile): MenuItem[] {
    const c = box(t.id);
    const rec = store.installed.find((a) => a.id === t.id);
    const cat = rec && installedApp(rec.id);
    const u = waiting.find((x) => x.app === t.id);
    const next = u?.definition && u.source ? findApp(t.id, u.source) : cat;
    const verb = (v: 'start' | 'stop' | 'restart', label: string, icon: MenuItem['icon']): MenuItem => ({ label, icon, disabled: !awake || !agentCan(`container_${v}`), title: needsAgent(`container_${v}`), run: () => confirmContainer(c!.id, v) });
    return [
      ...(c ? (c.health === 'exited' ? [verb('start', 'Start…', Icons.Play)] : [verb('restart', 'Restart…', Icons.RotateCcw), verb('stop', 'Stop…', Icons.Square)]) : []),
      ...(can('server', 'all') ? [{ label: 'Logs', icon: Icons.ScrollText, run: () => go('logs', t.id) }] : []),
      ...(cat ? [{ label: 'Details', icon: Icons.Info, run: () => go('apps', appSub(cat.id, rec.source)) }] : []),
      ...(u && next ? [{ label: 'Update…', icon: Icons.RefreshCw, disabled: !awake || !agentCan('app_update'), title: needsAgent('app_update'), run: () => confirmUpdate(next, rec!.tag, u.latest!, u.digest!, false, u.definition ? { source: u.source! } : undefined) }] : []),
      ...(cat ? [{ label: 'Remove…', icon: Icons.Trash2, danger: true, disabled: !awake || !agentCan('app_remove'), title: needsAgent('app_remove'), run: () => confirmRemove(cat) }] : []),
    ];
  }
</script>

<div class="c-page">
  <PageHead {title} lede={awake || !power.lastSnapshot.getTime() ? undefined : `As of ${fmtTime(power.lastSnapshot)}.`}>
    {#snippet actions()}{#if has('apps') && can('apps', 'all')}<Button variant="primary" onclick={() => go('apps')}>{#snippet icon()}<Icons.Plus />{/snippet}Add app</Button>{/if}{/snippet}
  </PageHead>

  {#if jobs}<Card title="Working"><JobList /></Card>{/if}

  <div class="c-grid" style:--min="220px">
    <Card><div class="c-stat"><h2 class="c-eyebrow">Running</h2><strong>{live.containers.filter((c) => c.health !== 'exited').length} of {live.containers.length}</strong><span>{live.containers.some((c) => c.health === 'exited') ? `${countWords(live.containers.filter((c) => c.health === 'exited').length, 'container has', 'containers have')} exited.` : 'All containers are up.'}</span></div></Card>
    {#if memMb}<Card><div class="c-stat"><h2 class="c-eyebrow">Memory in use</h2><strong>{fmtBytes(memMb * 1e6, true)}</strong><span>All containers. <a href="#/resources">Resources</a></span></div></Card>{/if}
    {#if has('apps')}<Card><div class="c-stat"><h2 class="c-eyebrow">Updates</h2><strong>{waiting.length ? `${waiting.length} waiting` : store.updates.checked ? 'Up to date' : 'Not checked'}</strong><span>{store.updates.checked ? `Checked ${fmtAgo(store.updates.checked)}.` : waiting.length ? 'Found when CirrusStore was checked.' : 'Checked only when you ask.'}</span></div></Card>{/if}
  </div>

  <Card title="Apps" info="Each app runs in containers of its own{store.host ? ` under ${store.host.runtime === 'podman' ? 'Podman' : 'Docker'}` : ''}.">
    {#snippet actions()}{#if store.installed.length && (can('apps', 'all') || can('server', 'all'))}<Button size="sm" disabled={checking} onclick={check}>{#snippet icon()}<Icons.RefreshCw />{/snippet}{checking ? 'Checking…' : 'Check for updates'}</Button>{/if}{/snippet}
    {#if tiles.length}
      <div class="c-scroll"><table class="c-table" style:--min-table="680px">
        <thead><tr><th scope="col">App</th><th scope="col">State</th><th scope="col">Version</th><th scope="col">Port</th>{#if memMb}<th scope="col">Memory</th>{/if}<th scope="col"><span class="sr-only">What to do</span></th></tr></thead>
        <tbody>
          {#each tiles as t (t.id)}
            {@const Icon = Icons[t.icon as keyof typeof Icons] ?? Icons.Package}
            {@const s = appState(t.id)}
            {@const c = box(t.id)}
            {@const rec = store.installed.find((a) => a.id === t.id)}
            {@const u = waiting.find((x) => x.app === t.id)}
            {@const items = menu(t)}
            <tr>
              <th scope="row"><span class="n"><IconTile color={t.color} size={32}><Icon /></IconTile><span class="c-item"><span>{t.name}</span>{#if sourceNote(rec?.source)}<span>{sourceNote(rec?.source)}</span>{/if}{#if rec?.services?.length}<span>{rec.services.length + 1} containers</span>{/if}</span></span></th>
              <td><span class="st" title={c?.upSince && awake ? `Up for ${fmtDuration(clock.now - c.upSince.getTime())}` : undefined}><StatusDot tone={s.tone} />{runningJob(t.id) ? 'Working' : awake && c?.health === 'healthy' ? 'Healthy' : s.word}</span></td>
              <td><code>{rec?.tag ?? c?.tag ?? '–'}</code>{#if u}<small><a href="#/updates">{u.latest === rec?.tag ? 'new definition' : `${u.latest} is out`}</a></small>{:else if c?.tag === 'latest'}<small class="c-warn">not pinned</small>{/if}</td>
              <td><code>:{t.port}</code>{#if t.url}<small>{t.url.replace(/^.*:/, 'HTTPS on :')}</small>{/if}{#if t.local}<small>closed to the network</small>{/if}</td>
              {#if memMb}<td>{memOf(t.id) ? fmtBytes(memOf(t.id) * 1e6) : '–'}</td>{/if}
              <td class="r"><span class="b">{#if appUrl(t)}<a class="open" href={appUrl(t)} target="_blank" rel="noopener noreferrer" aria-label="Open {t.name}" onclick={(e) => openApp(e, t.name)}><Icons.ArrowUpRight size={15} />Open</a>{/if}{#if items.length}<Menu {items} label="More for {t.name}" />{/if}</span></td>
            </tr>
          {/each}
        </tbody>
      </table></div>
    {:else}<div class="c-empty"><p>No apps yet.</p>{#if has('apps')}<a class="c-link" href="#/apps">Open CirrusStore</a>{/if}</div>{/if}
  </Card>

  {#if others.length}
    <Card title="Other containers" info="Helpers of another app, or leftovers CirrusUX didn't start. It never removes them by itself.">
      <ul class="c-list">
        {#each others as c (c.id)}
          {@const off = c.health === 'exited'}
          <li>
            <IconTile tone={off ? 'warn' : 'neutral'}><Icons.Package /></IconTile>
            <div class="c-item"><span>{c.app}</span><span>{off ? 'Exited' : 'Running'} · image <code>{c.image}:{c.tag}</code> · container <code>{c.name}</code></span></div>
            <div class="c-end">
              {#if can('server', 'all')}<Button size="sm" variant="ghost" label="Logs" aria-label="Logs of {c.app}" onclick={() => go('logs', c.name)}>{#snippet icon()}<Icons.ScrollText />{/snippet}</Button>{/if}
              <Button size="sm" variant="ghost" label={off ? 'Start…' : 'Stop…'} aria-label="{off ? 'Start' : 'Stop'} {c.app}" disabled={!awake || !agentCan(off ? 'container_start' : 'container_stop')} title={needsAgent(off ? 'container_start' : 'container_stop')} onclick={() => confirmContainer(c.id, off ? 'start' : 'stop')}>{#snippet icon()}{#if off}<Icons.Play />{:else}<Icons.Square />{/if}{/snippet}</Button>
            </div>
          </li>
        {/each}
      </ul>
    </Card>
  {/if}
</div>

<style>
  .n { display: flex; align-items: center; gap: 12px; }
  .n .c-item > :nth-child(2) { font-weight: 400; }
  .st { display: inline-flex; align-items: center; gap: 8px; }
  td small { display: block; font-size: 0.8rem; }
  .b { display: inline-flex; align-items: center; gap: 6px; }
  .open { display: inline-flex; align-items: center; gap: 7px; min-height: 32px; padding: 0 12px; border: 1px solid var(--border-strong); border-radius: 9px; background: var(--surface-2); color: var(--text); font-size: 0.867rem; font-weight: 600; text-decoration: none; }
  .open:hover { background: var(--surface-3); }
</style>
