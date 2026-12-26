<script lang="ts">
  // One app's page: what it can reach, the owner's choices, the exact file
  // an install writes (from the gateway, with the server's own settings),
  // then Install or Remove. Everything is checked again on the server.
  import { untrack } from 'svelte';
  import Card from '../components/Card.svelte';
  import IconTile from '../components/IconTile.svelte';
  import PageHead from '../components/PageHead.svelte';
  import NeedsServer from '../components/NeedsServer.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import Toggle from '../components/Toggle.svelte';
  import JobList from './JobList.svelte';
  import * as Icons from '../icons';
  import { api, can, mode, sleeps } from '../api.svelte';
  import { appKey, BUILT_IN, cleanOptions, defaultOptions, needsMessage, sourceLabel, type AppOptions } from '../catalogue';
  import { findApp, isInstalled, runningJob, store } from '../state/store.svelte';
  import { agentCan, needsAgent, UPDATE_HINT } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { useCrumbs } from '../shell/crumbs.svelte';
  import { ui } from '../state/ui.svelte';
  import { fmtDay } from '../time.svelte';
  import { confirmInstall, confirmRemove } from '../state/actions';

  let options = $state<AppOptions>({ ports: {}, media: {}, env: {}, devices: {} });
  let preview = $state<{ file?: string; content?: string; error?: string; warnings?: string[] } | null>(null);
  let previewing = $state(false);

  // #/apps/<id>, or #/apps/<source>/<id>.
  const parts = $derived(ui.sub.split('/').map(decodeURIComponent));
  const app = $derived(parts.length > 1 ? (findApp(parts[1], parts[0]) ?? store.catalogue.find((a) => a.id === parts[1] && a.source === parts[0])) : findApp(parts[0]));
  useCrumbs(() => [{ label: app?.name ?? parts[parts.length - 1] }]);
  const installed = $derived(app ? isInstalled(app.id) : false);
  const job = $derived(app ? runningJob(app.id) : undefined);
  const appsDir = $derived(store.host?.appsDir ?? '/srv/cirrusux/apps');
  const may = $derived(can('apps', 'all'));
  const awake = $derived(power.state === 'awake');
  const Icon = $derived(app ? (Icons[app.icon as keyof typeof Icons] ?? Icons.Package) : Icons.Package);

  // A fresh page starts from the app's suggestions, before it's drawn. Only
  // a different app resets them: each poll brings a new store.host.
  let lastId = '';
  $effect.pre(() => {
    if (app && appKey(app) !== lastId) {
      lastId = appKey(app);
      options = defaultOptions(app, untrack(() => store.host?.mediaRoots[0]));
      preview = null;
    } else if (!app) lastId = '';
  });

  // Live, the gateway renders the file with the server's settings, a
  // moment after the last change.
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    if (!app || installed || app.unavailable || app.needsVersion || !mode.live || !may) return;
    const body = JSON.stringify({ app: app.id, store: app.source || BUILT_IN, options: cleanOptions(app, $state.snapshot(options)) });
    clearTimeout(timer);
    previewing = true;
    timer = setTimeout(async () => {
      try {
        preview = await api('/api/apps/preview', { method: 'POST', body });
      } catch (e) {
        preview = { error: (e as Error).message };
      }
      previewing = false;
    }, 400);
  });

  const blocked = $derived.by(() => {
    if (!app) return 'No app';
    if (app.unavailable) return app.unavailable;
    if (app.needsVersion) return needsMessage(app.needsVersion);
    if (!agentCan('app_install')) return needsAgent('app_install') ?? UPDATE_HINT;
    if (job) return `${job.action === 'install' ? 'Installing' : 'Removing'}…`;
    if (mode.live && !awake) return `${mode.server} is asleep: wake it first`;
    if (mode.live && (previewing || !preview)) return 'Checking…';
    if (preview?.error) return 'Fix the choices above first';
    return '';
  });

  const rec = $derived(store.installed.find((a) => a.id === app?.id));
  const openUrl = $derived(rec ? `${rec.https ? 'https' : 'http'}://${mode.serverHost}:${rec.mainPort}/` : '');
  const memory = $derived(!app?.minMemoryMB ? '' : app.minMemoryMB >= 1024 ? `${app.minMemoryMB / 1024} GB` : `${app.minMemoryMB} MB`);
  const media = $derived(app?.volumes.filter((v) => v.kind === 'media') ?? []);
  const own = $derived(app?.volumes.filter((v) => v.kind !== 'media') ?? []);
  const choices = $derived((app?.env ?? []).filter((e) => e.choices));
  const extras = $derived((app?.devices ?? []).filter((d) => d.optional));
  const fixedDevices = $derived((app?.devices ?? []).filter((d) => !d.optional || (options.devices?.[d.path] ?? false)));
  const port = (p: { name: string; host: number }) => options.ports?.[p.name] ?? p.host;
  const jobsHere = $derived(store.jobs.some((j) => j.app === app?.id));
</script>

{#if !app}
  <PageHead title={store.catalogue.length ? 'No such app' : 'Loading the catalogue…'} lede={store.catalogue.length ? "No catalogue this server trusts has it. It may have been taken out, or renamed." : undefined} />
{:else}
  <div class="c-page">
    <PageHead title={app.name} lede={app.description} />
    {#if jobsHere}<Card title="Progress"><JobList app={app.id} /></Card>{/if}
    {#if !awake && mode.live && !installed && !app.unavailable && !app.needsVersion && may}<NeedsServer what="Installing needs what is" />{/if}
    <div class="c-side">
      <div class="c-stack">
        {#if app.notes}<Card title="Good to know"><p class="muted">{app.notes}</p></Card>{/if}

        <Card title={installed ? 'What it uses' : 'What installing changes'} subtitle={installed ? undefined : 'You see this again, with the exact file it writes, before anything happens.'}>
          <ol>
            <li><div class="c-item"><span>{installed ? 'Its image' : 'Downloads the image'}</span><span><code>{app.image}:{rec?.tag ?? app.tag}</code>, pinned by its digest.</span></div></li>
            {#if own.length}<li><div class="c-item"><span>{installed ? 'Its folder' : 'Creates its folder'}</span><span><code>{appsDir}/{app.id}</code>, for its {own.map((v) => ({ config: 'settings', cache: 'cache', data: 'data', media: '' })[v.kind]).filter((v, i, l) => l.indexOf(v) === i).join(' and ')}.</span></div></li>{/if}
            {#each media as v}
              <li><div class="c-item"><span>{installed ? 'Uses' : 'Gives it'} the {(v.label ?? v.name).toLowerCase()}, {v.writable ? 'to read and change' : 'read-only'}</span><span>{#if !installed}<code>{options.media?.[v.name]}</code>.{' '}{/if}{v.writable ? 'It can add, change and delete files there.' : "It can't change or delete them."}</span></div></li>
            {/each}
            {#each app.ports as p}
              <li><div class="c-item"><span>{installed ? 'Its port' : 'Opens a port on your network'}{app.ports.length > 1 ? `, ${p.name}` : ''}</span><span><code>:{installed && rec && (p.main || app.ports.length === 1) ? rec.mainPort : port(p)}{p.protocol && p.protocol !== 'tcp' ? `/${p.protocol}` : ''}</code>{p.https ? ', over https' : ''}. CirrusUX doesn't open it to the internet.</span></div></li>
            {/each}
            {#each fixedDevices as d}<li><div class="c-item"><span>{d.why}</span><span><code>{d.path}</code>{d.hostGroups?.length ? `, joining ${d.hostGroups.join(', ')}` : ''}</span></div></li>{/each}
          </ol>
        </Card>

        {#if !installed && may && !app.unavailable && !app.needsVersion}
          <Card title="Your choices" subtitle="What it suggests fits most servers.">
            <div class="c-grid" style:--min="240px">
              {#each app.ports as p}<label class="c-field">Port{app.ports.length > 1 ? `: ${p.name}` : ''}<input class="c-input mono" type="number" min="1024" max="65535" bind:value={options.ports![p.name]} /></label>{/each}
              {#each media as v}<label class="c-field">{v.label ?? v.name}<input class="c-input mono" bind:value={options.media![v.name]} spellcheck="false" /><small>{v.writable ? 'It may change what is in this folder.' : 'It may only read this folder.'}</small></label>{/each}
              {#each choices as e}<label class="c-field">{e.label ?? e.name}<select class="c-input" bind:value={options.env![e.name]}>{#each e.choices ?? [] as c}<option value={c}>{c}</option>{/each}</select></label>{/each}
            </div>
            {#each extras as d}<Toggle bind:checked={options.devices![d.path]} label={d.why} hint="{d.path}{d.hostGroups?.length ? `, joining ${d.hostGroups.join(', ')}` : ''}" />{/each}
            {#if !mode.live}<p class="c-small faint">Sample data: the real panel shows here the exact file it writes, made with the server's own settings.</p>
            {:else if preview?.error}<p class="c-note c-bad" role="alert"><Icons.TriangleAlert />{preview.error}</p>
            {:else if preview?.file}
              {#each preview.warnings ?? [] as w}<p class="c-note c-warn"><Icons.TriangleAlert />{w}</p>{/each}
              <details><summary>What it writes: <code>{preview.file}</code></summary><pre class="c-pre" style:--max="280px">{preview.content}</pre></details>
            {:else}<p class="c-small faint">Checking with {mode.server}…</p>{/if}
          </Card>
        {/if}

        <Card title="It can't" subtitle="Limits every app from CirrusStore runs under, whatever it asks for.">
          <ul class="cant">
            <li><Icons.ShieldCheck size={16} />Use {mode.server}'s network directly</li>
            <li><Icons.ShieldCheck size={16} />Have extra privileges on {mode.server}</li>
            <li><Icons.ShieldCheck size={16} />Read other apps' folders</li>
            <li><Icons.ShieldCheck size={16} />Change version without you</li>
          </ul>
        </Card>
      </div>

      <div class="c-stack aside">
        <Card>
          <div class="who"><IconTile color={app.color} size={52}><Icon /></IconTile><div class="c-item"><strong>{app.name}</strong><span>{app.group}</span></div></div>
          {#if app.needsVersion}<Badge tone="warn">Needs CirrusUX {app.needsVersion}</Badge>{/if}
          {#if installed}
            {#if openUrl}<a class="big" href={openUrl} target="_blank" rel="noopener noreferrer"><Icons.ArrowUpRight size={17} />Open</a>{/if}
            <Button variant="danger" disabled={!!job || (mode.live && !awake) || !agentCan('app_remove')} title={needsAgent('app_remove')} onclick={() => confirmRemove(app)}>{#snippet icon()}<Icons.Trash2 />{/snippet}Remove…</Button>
            <p class="c-small faint">Removing it keeps its folder in the archive until you delete it.</p>
          {:else}
            <Button variant="primary" size="lg" disabled={!!blocked} onclick={() => confirmInstall(app, $state.snapshot(options), preview?.file ? { file: preview.file, content: preview.content ?? '' } : null)}>{#snippet icon()}<Icons.Download />{/snippet}Install…</Button>
            <p class="c-small faint">{blocked || `You confirm on the next step. Removing it later keeps its folder until you delete it.${sleeps() ? ` Installing keeps ${mode.server} awake until it's done.` : ''}`}</p>
          {/if}
        </Card>
        <Card>
          <dl class="c-facts">
            <div><dt>Version</dt><dd class="mono">{rec?.tag ?? app.tag}</dd></div>
            {#if rec}<div><dt>Installed</dt><dd>{fmtDay(rec.installed)}</dd></div>{/if}
            <div><dt>Source</dt><dd>{sourceLabel(app.source)}</dd></div>
            <div><dt>Signature</dt><dd>{#if app.source && app.source !== BUILT_IN}<Badge tone="ok">{#snippet icon()}<Icons.ShieldCheck size={12} />{/snippet}Checked</Badge>{:else}Part of CirrusUX{/if}</dd></div>
            {#if memory}<div><dt>Memory</dt><dd>About {memory}</dd></div>{/if}
            {#if app.minVersion}<div><dt>Needs</dt><dd>CirrusUX {app.minVersion} or newer</dd></div>{/if}
            <div><dt>Website</dt><dd><a href={app.website} target="_blank" rel="noopener noreferrer">{app.website.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '')}</a></dd></div>
          </dl>
        </Card>
      </div>
    </div>
  </div>
{/if}

<style>
  ol { list-style: none; counter-reset: n; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 16px; }
  ol li { counter-increment: n; display: flex; gap: 13px; }
  ol li::before { content: counter(n); flex: none; display: grid; place-items: center; width: 24px; height: 24px; border-radius: 50%; background: var(--surface-3); font-size: 0.8rem; font-weight: 600; }
  .cant { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr)); gap: 12px; font-size: 0.9rem; color: var(--text-muted); }
  .cant li { display: flex; gap: 10px; align-items: center; }
  .cant :global(svg) { flex: none; color: var(--ok); }
  .who { display: flex; align-items: center; gap: 14px; }
  .who strong { font-size: 1.134rem; }
  .big { display: flex; align-items: center; justify-content: center; gap: 8px; min-height: 44px; border-radius: 12px; background: var(--accent); color: var(--on-accent); font-weight: 600; text-decoration: none; }
  @media (max-width: 1099px) { .aside { order: -1; } }
  summary { cursor: pointer; font-size: 0.9rem; color: var(--text-muted); }
  details pre { margin-top: 10px; }
</style>
