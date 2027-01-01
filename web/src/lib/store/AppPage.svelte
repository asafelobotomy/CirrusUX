<script lang="ts">
  // One app's page: what it can reach, the owner's choices, the exact file
  // an install writes (from the gateway, with the server's own settings),
  // then Install or Remove. Everything is checked again on the server.
  import { onMount, untrack } from 'svelte';
  import Card from '../components/Card.svelte';
  import IconTile from '../components/IconTile.svelte';
  import PageHead from '../components/PageHead.svelte';
  import NeedsServer from '../components/NeedsServer.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import Toggle from '../components/Toggle.svelte';
  import AddressFields from './AddressFields.svelte';
  import JobList from './JobList.svelte';
  import PasswordCard from '../vault/PasswordCard.svelte';
  import * as Icons from '../icons';
  import { api, can, mode } from '../api.svelte';
  import { appKey, BUILT_IN, cleanOptions, OWN, defaultOptions, needsMessage, runningOptions, sourceLabel, suggestedHTTPS, webPorts, type AppOptions, type CatalogueApp } from '../catalogue';
  import { movable, ownFolders, placeLabel } from '../catalogue';
  import { defaults, loadDefaults } from '../state/appDefaults.svelte';
  import { fmtBytes } from '../format';
  import { appUrl } from '../installed/open';
  import { findApp, isInstalled, runningJob, store } from '../state/store.svelte';
  import { agentCan, live, needsAgent, UPDATE_HINT } from '../state/live.svelte';
  import { portProblem, takenPorts } from './ports';
  import { power } from '../state/power.svelte';
  import { useCrumbs } from '../shell/crumbs.svelte';
  import { go, ui } from '../state/ui.svelte';
  import { definitionOf } from './own';
  import { fmtDay } from '../time.svelte';
  import { confirmConfigure, confirmInstall, confirmOwn, confirmRemove } from '../state/actions';

  // A definition of the owner's own, to look over before it's sent.
  let { draft }: { draft?: CatalogueApp } = $props();

  let options = $state<AppOptions>({ ports: {}, media: {}, env: {}, devices: {} });
  let preview = $state<{ file?: string; content?: string; error?: string; warnings?: string[] } | null>(null);
  let previewing = $state(false);

  // #/apps/<id>, or #/apps/<source>/<id>.
  const parts = $derived(ui.sub.split('/').map(decodeURIComponent));
  const app = $derived(draft ?? (parts.length > 1 ? (findApp(parts[1], parts[0]) ?? store.catalogue.find((a) => a.id === parts[1] && a.source === parts[0])) : findApp(parts[0])));
  onMount(() => void loadDefaults());
  useCrumbs(() => [{ label: app?.name ?? parts[parts.length - 1] }]);
  const installed = $derived(app && !draft ? isInstalled(app.id) : false);
  const job = $derived(app ? runningJob(app.id) : undefined);
  const appsDir = $derived(store.host?.appsDir ?? '/srv/cirrusux/apps');
  const may = $derived(can('apps', 'all'));
  const awake = $derived(power.state === 'awake');
  const Icon = $derived(app ? (Icons[app.icon as keyof typeof Icons] ?? Icons.Package) : Icons.Package);

  // A fresh page starts from the app's suggestions, before it's drawn. Only
  // a different app resets them: each poll brings a new store.host.
  // An installed app starts from the choices it runs with, and again when
  // the server reports other ones (after Change settings).
  const rec = $derived(store.installed.find((a) => a.id === app?.id));
  const running = $derived(app && rec?.options ? runningOptions(app, rec.options, store.host?.mediaRoots[0]) : null);
  // An app that only works over HTTPS starts with an address there.
  const startHTTPS = $derived(app && !rec ? suggestedHTTPS(app, store.host?.tailnet, webPorts(store.installed)) : undefined);
  let lastId = '';
  $effect.pre(() => {
    const key = app ? `${appKey(app)} ${rec?.options ? JSON.stringify(rec.options) : ''} ${!rec && !!defaults.now} ${!rec && !!startHTTPS}` : '';
    if (app && key !== lastId) {
      lastId = key;
      options = untrack(() => (running ? structuredClone($state.snapshot(running)) : { ...defaultOptions(app, store.host?.mediaRoots[0], defaults.now), ...(startHTTPS ? { tailnet: startHTTPS } : {}) }));
      preview = null;
    } else if (!app) lastId = '';
  });
  // A port that is out of range or taken says so at its field, not only when the job fails.
  const taken = $derived(app ? takenPorts(app.id, store.installed, live.containers, mode.live && mode.local && mode.setup === 'single' ? Number(globalThis.location?.port) || undefined : undefined) : []);
  const portHint = (p: { name: string }) =>
    portProblem(options.ports?.[p.name], [...taken, ...(app?.ports ?? []).filter((q) => q.name !== p.name).map((q) => ({ port: options.ports?.[q.name] ?? 0, by: `Its ${q.name} port` }))]);
  const badPort = $derived(!!app && app.ports.some((p) => portHint(p)));
  const changed = $derived(!!app && !!running && JSON.stringify(cleanOptions(app, $state.snapshot(options))) !== JSON.stringify(cleanOptions(app, $state.snapshot(running))));
  const cantChange = $derived.by(() => {
    if (!agentCan('app_configure')) return needsAgent('app_configure') ?? UPDATE_HINT;
    if (job) return 'Wait for the job to finish';
    if (mode.live && !awake) return `${mode.server} is asleep: wake it first`;
    if (!changed) return 'Nothing changed';
    if (badPort) return 'Choose another port first';
    return '';
  });

  // Live, the gateway renders the file with the server's settings, a
  // moment after the last change.
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    if (!app || installed || app.unavailable || app.needsVersion || !mode.live || !may) return;
    const body = JSON.stringify({ app: app.id, store: app.source || BUILT_IN, options: cleanOptions(app, $state.snapshot(options)), definition: draft ? definitionOf(draft) : undefined });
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
    if (job) return 'Wait for the job to finish';
    if (mode.live && !awake) return `${mode.server} is asleep. Wake it first`;
    if (badPort) return 'Choose another port first';
    if (mode.live && (previewing || !preview)) return 'Checking…';
    if (preview?.error) return 'Fix the choices above first';
    return '';
  });

  const openUrl = $derived(rec ? appUrl({ https: !!rec.https, port: rec.mainPort, url: rec.url, local: rec.options?.local }) : '');
  const memory = $derived(!app?.minMemoryMB ? '' : app.minMemoryMB >= 1024 ? `${app.minMemoryMB / 1024} GB` : `${app.minMemoryMB} MB`);
  const media = $derived(app?.volumes.filter((v) => v.kind === 'media') ?? []);
  const places = $derived((defaults.now?.places.length ?? 0) > 1 && app ? movable(app) : []);
  const choices = $derived((app?.env ?? []).filter((e) => e.choices));
  const extras = $derived((app?.devices ?? []).filter((d) => d.optional));
  const fixedDevices = $derived((app?.devices ?? []).filter((d) => !d.optional || ((installed && running ? running : options).devices?.[d.path] ?? false)));
  // An installed app's list shows what it runs with, not what is being typed.
  const shown = $derived(installed && running ? running : options);
  const web = $derived(!!app && (app.ports.find((p) => p.main) ?? app.ports[0])?.protocol !== 'udp');
  const https = $derived(!shown.tailnet ? '' : (installed && rec?.url) || `https://${store.host?.tailnet?.name ?? mode.serverHost}:${shown.tailnet}`);
  const closed = (p: { main?: boolean }) => !!shown.local && (p.main || app?.ports.length === 1);
  // Without recorded choices, never the disk a new app would get.
  const own = $derived(app ? ownFolders(app, installed ? (running ?? {}) : options, appsDir) : []);
  const port = (p: { name: string; host: number }) => shown.ports?.[p.name] ?? p.host;
  const jobsHere = $derived(store.jobs.some((j) => j.app === app?.id));
</script>

{#if !app}
  <PageHead title={store.catalogue.length ? 'No such app' : 'Loading…'} lede={store.catalogue.length ? "It may have been removed or renamed." : undefined} />
{:else}
  <div class="c-page">
    <PageHead title={app.name} lede={app.description} />
    {#if jobsHere}<Card title="Progress"><JobList app={app.id} /></Card>{/if}
    {#if installed}<PasswordCard {app} />{/if}
    {#if !awake && mode.live && !installed && !app.unavailable && !app.needsVersion && may}<NeedsServer what="Installing needs what is" />{/if}
    <div class="c-side">
      <div class="c-stack">
        {#if app.notes}<Card title="Good to know"><p class="muted">{app.notes}</p></Card>{/if}

        <Card title={installed ? 'What it uses' : 'What changes'} subtitle={installed ? undefined : 'You confirm this before it installs.'}>
          <ol>
            <li><div class="c-item"><span>{installed ? 'Its image' : 'Downloads the image'}</span><span><code>{app.image}:{rec?.tag ?? app.tag}</code>, pinned by its digest.</span></div></li>
            {#each app.services ?? [] as s}<li><div class="c-item"><span>Runs its {s.name} beside it</span><span><code>{s.image}:{s.tag}</code>. Only {app.name} can reach it.</span></div></li>{/each}
            {#each own as f (f.dir)}<li><div class="c-item"><span>{installed ? 'Its folder' : 'Creates its folder'}{own.length > 1 ? ` for ${f.holds}` : ''}</span><span><code>{f.dir}</code>{own.length > 1 ? '' : `, for its ${f.holds}`}.</span></div></li>{/each}
            {#each media as v}
              <li><div class="c-item"><span>{installed ? 'Uses' : 'Gives it'} the {(v.label ?? v.name).toLowerCase()}, {v.writable ? 'to read and change' : 'read-only'}</span><span>{#if !installed || running}<code>{shown.media?.[v.name]}</code>.{' '}{/if}{v.writable ? 'It can add, change and delete files there.' : "It can't change or delete them."}</span></div></li>
            {/each}
            {#each app.ports as p}
              <li><div class="c-item"><span>{installed ? 'Its port' : closed(p) ? `Opens a port only ${mode.server} can reach` : 'Opens a port on your network'}{app.ports.length > 1 ? `, ${p.name}` : ''}</span><span><code>:{installed && rec && !running && (p.main || app.ports.length === 1) ? rec.mainPort : port(p)}{p.protocol && p.protocol !== 'tcp' ? `/${p.protocol}` : ''}</code>{p.https ? ', over https' : ''}. {closed(p) ? 'Closed to your network.' : 'Not open to the internet.'}</span></div></li>
            {/each}
            {#if https}<li><div class="c-item"><span>{installed ? 'Its HTTPS address' : 'Gets an HTTPS address'}</span><span><code>{https}</code>. Only devices on your tailnet can open it.</span></div></li>{/if}
            {#if app.login && !installed}<li><div class="c-item"><span>Makes a password to sign in with</span><span>You see it once, after the install.</span></div></li>{/if}
            {#if app.network}<li><div class="c-item"><span>{installed ? 'Shares' : 'Joins'} a private network, {app.network}</span><span>Apps on it reach {app.name} at <code>{app.id}:{app.ports.find((p) => p.main)?.same ? port(app.ports.find((p) => p.main) ?? app.ports[0]) : (app.ports.find((p) => p.main) ?? app.ports[0]).container}</code>.</span></div></li>{/if}
            {#each fixedDevices as d}<li><div class="c-item"><span>{d.why}</span><span><code>{d.path}</code>{d.hostGroups?.length ? `, joining ${d.hostGroups.join(', ')}` : ''}</span></div></li>{/each}
          </ol>
        </Card>

        {#if !installed && may && !app.unavailable && !app.needsVersion}
          <Card title="Your choices" subtitle="The defaults fit most servers.">
            <div class="c-grid" style:--min="240px">
              {#each app.ports as p}<label class="c-field">Port{app.ports.length > 1 ? `: ${p.name}` : ''}<input class="c-input mono" type="number" min="1024" max="65535" bind:value={options.ports![p.name]} aria-invalid={portHint(p) ? 'true' : undefined} /><small class:c-bad={!!portHint(p)} role={portHint(p) ? 'alert' : undefined}>{portHint(p) || '1024 to 65535.'}</small></label>{/each}
              {#each media as v}<label class="c-field">{v.label ?? v.name}<input class="c-input mono" bind:value={options.media![v.name]} spellcheck="false" /><small>{v.writable ? 'It may change what is in this folder.' : 'It may only read this folder.'} Made if missing.</small></label>{/each}
              {#each places as v}<label class="c-field">{placeLabel(app, v)}<select class="c-input mono" bind:value={options.places![v.name]}>{#each defaults.now?.places ?? [] as p}<option value={p.path} disabled={!!p.problem}>{p.path} ({p.problem ? 'not usable now' : `${fmtBytes(p.free)} free`})</option>{/each}</select><small>{defaults.now?.places.find((p) => p.path === options.places?.[v.name])?.backedUp || v.kind === 'cache' ? 'Stays there once installed.' : 'Stays there once installed. Not in the nightly backup.'}</small></label>{/each}
              {#each choices as e}<label class="c-field">{e.label ?? e.name}<select class="c-input" bind:value={options.env![e.name]}>{#each e.choices ?? [] as c}<option value={c}>{c}</option>{/each}</select></label>{/each}
            </div>
            {#each extras as d}<Toggle bind:checked={options.devices![d.path]} label={d.why} hint="{d.path}{d.hostGroups?.length ? `, joining ${d.hostGroups.join(', ')}` : ''}" />{/each}
            {#if web}<AddressFields bind:options app={app.id} needed={app.needsHTTPS} />{/if}
            {#if !mode.live}<p class="c-small faint">Sample data. The real panel shows the exact file here.</p>
            {:else if preview?.error}<p class="c-note c-bad" role="alert"><Icons.TriangleAlert />{preview.error}</p>
            {:else if preview?.file}
              {#each preview.warnings ?? [] as w}<p class="c-note c-warn"><Icons.TriangleAlert />{w}</p>{/each}
              <details><summary>Writes: <code>{preview.file}</code></summary><pre class="c-pre" style:--max="280px">{preview.content}</pre></details>
            {:else}<p class="c-small faint">Checking with {mode.server}…</p>{/if}
          </Card>
        {/if}

        {#if installed && running && may && (app.ports.length || media.length || choices.length || extras.length)}
          <Card title="Settings" subtitle="Changing them restarts {app.name}. Its version and data stay.">
            <div class="c-grid" style:--min="240px">
              {#each app.ports as p}<label class="c-field">Port{app.ports.length > 1 ? `: ${p.name}` : ''}<input class="c-input mono" type="number" min="1024" max="65535" bind:value={options.ports![p.name]} aria-invalid={portHint(p) ? 'true' : undefined} /><small class:c-bad={!!portHint(p)} role={portHint(p) ? 'alert' : undefined}>{portHint(p) || '1024 to 65535.'}</small></label>{/each}
              {#each media as v}<label class="c-field">{v.label ?? v.name}<input class="c-input mono" bind:value={options.media![v.name]} spellcheck="false" /><small>{v.writable ? 'It may change what is in this folder.' : 'It may only read this folder.'} Made if missing.</small></label>{/each}
              {#each choices as e}<label class="c-field">{e.label ?? e.name}<select class="c-input" bind:value={options.env![e.name]}>{#each e.choices ?? [] as c}<option value={c}>{c}</option>{/each}</select></label>{/each}
            </div>
            {#each extras as d}<Toggle bind:checked={options.devices![d.path]} label={d.why} hint="{d.path}{d.hostGroups?.length ? `, joining ${d.hostGroups.join(', ')}` : ''}" />{/each}
            {#if web}<AddressFields bind:options app={app.id} needed={app.needsHTTPS} />{/if}
            <div><Button disabled={!!cantChange} title={cantChange} onclick={() => confirmConfigure(app, $state.snapshot(options))}>{#snippet icon()}<Icons.Settings />{/snippet}Change settings…</Button></div>
          </Card>
        {/if}
        <Card title="It can't" info="These limits apply to every app here.">
          <ul class="cant">
            <li><Icons.ShieldCheck size={16} />Use {mode.server}'s network directly</li>
            <li><Icons.ShieldCheck size={16} />Have extra privileges on {mode.server}</li>
            <li><Icons.ShieldCheck size={16} />Read other apps' folders</li>
            <li><Icons.ShieldCheck size={16} />Update without you</li>
          </ul>
        </Card>
      </div>

      <div class="c-stack aside">
        <Card>
          <div class="who"><IconTile color={app.color} size={52}><Icon /></IconTile><div class="c-item"><strong>{app.name}</strong><span>{app.group}</span></div></div>
          {#if app.needsVersion}<Badge tone="warn">Needs CirrusUX {app.needsVersion}</Badge>{/if}
          {#if installed}
            {#if openUrl}<a class="big" href={openUrl} target="_blank" rel="noopener noreferrer"><Icons.ArrowUpRight size={17} />Open</a>{:else}<p class="c-small faint">Only {mode.server} itself can open it: its port is closed to the network.</p>{/if}
            {#if app.source === OWN && store.host?.ownApps}<Button onclick={() => go('apps', `new/${app.id}`)}>{#snippet icon()}<Icons.Pencil />{/snippet}Edit</Button>{/if}
            <Button variant="danger" disabled={!!job || (mode.live && !awake) || !agentCan('app_remove')} title={needsAgent('app_remove')} onclick={() => confirmRemove(app)}>{#snippet icon()}<Icons.Trash2 />{/snippet}Remove…</Button>
            <p class="c-small faint">Its folder is kept in the archive.</p>
          {:else if draft}
            <Button variant="primary" size="lg" disabled={!!blocked} onclick={() => confirmOwn(draft, $state.snapshot(options), !!rec, preview?.file ? { file: preview.file, content: preview.content ?? '' } : null)}>{#snippet icon()}<Icons.Download />{/snippet}{rec ? 'Change…' : 'Install…'}</Button>
            <p class="c-small faint">{blocked || 'You confirm on the next step.'}</p>
          {:else}
            <Button variant="primary" size="lg" disabled={!!blocked} onclick={() => confirmInstall(app, $state.snapshot(options), preview?.file ? { file: preview.file, content: preview.content ?? '' } : null)}>{#snippet icon()}<Icons.Download />{/snippet}Install…</Button>
            <p class="c-small faint">{blocked || `You confirm on the next step.`}</p>
          {/if}
        </Card>
        <Card>
          <dl class="c-facts">
            <div><dt>Version</dt><dd class="mono">{rec?.tag ?? app.tag}</dd></div>
            {#if rec}<div><dt>Installed</dt><dd>{fmtDay(rec.installed)}</dd></div>{/if}
            <div><dt>Source</dt><dd>{sourceLabel(draft ? OWN : app.source)}</dd></div>
            <div><dt>Signature</dt><dd>{#if app.source === OWN || draft}None. You described it yourself{:else if app.source && app.source !== BUILT_IN}<Badge tone="ok">{#snippet icon()}<Icons.ShieldCheck size={12} />{/snippet}Checked</Badge>{:else}Part of CirrusUX{/if}</dd></div>
            {#if memory}<div><dt>Memory</dt><dd>About {memory}</dd></div>{/if}
            {#if app.minVersion}<div><dt>Needs</dt><dd>CirrusUX {app.minVersion} or newer</dd></div>{/if}
            {#if app.website}<div><dt>Website</dt><dd><a href={app.website} target="_blank" rel="noopener noreferrer">{app.website.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '')}</a></dd></div>{/if}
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
  small.c-bad { color: var(--bad); }
</style>
