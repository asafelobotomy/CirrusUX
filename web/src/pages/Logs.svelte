<script lang="ts">
  // Recent logs of a container or one of CirrusUX's own units, or the bugs
  // language models reported (kept by the gateway), fetched on
  // request (never a stream that keeps the server busy). "Follow" refreshes
  // every 5 s and stops by itself after 5 minutes. "Explain this" sends the
  // chosen lines to the assistant, which masks addresses and secrets first.
  import { onDestroy, untrack } from 'svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import { api, mode, has } from '../lib/api.svelte';
  import { live } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { store } from '../lib/state/store.svelte';
  import { sendAction } from '../lib/state/actions';
  import { askAssistant } from '../lib/state/assistant.svelte';
  import { go, toast, ui } from '../lib/state/ui.svelte';
  import { reportLine, useLine, type ModelReport, type ModelUse } from '../lib/modelReports';
  import { plainLine } from '../lib/format';
  import { fmtTime } from '../lib/time.svelte';
  import { Play, RefreshCw, Sparkles, Square } from '../lib/icons';

  interface Source { value: string; label: string; kind: string }
  const apps = $derived<Source[]>([
    ...live.containers.map((c) => ({ value: `container:${c.name}`, label: c.app, kind: 'Container' })),
    ...store.installed.filter((a) => a.runtime === 'podman' && !live.containers.some((c) => c.name === `cirrusux-${a.id}`))
      .map((a) => ({ value: `unit:cirrusux-${a.id}.service`, label: `${a.name} (service)`, kind: 'Service' })),
  ]);
  // What the gateway keeps itself, so it opens while the server sleeps.
  const REPORTS = 'reports', USE = 'model-use', GATEWAY = 'gateway';
  const kept: Record<string, () => Promise<string[]>> = {
    [REPORTS]: async () => (await api<ModelReport[]>('/api/model-reports')).slice(-count).map(reportLine),
    [USE]: async () => (await api<ModelUse[]>('/api/model-use')).slice(-count).map(useLine),
    [GATEWAY]: () => api<string[]>(`/api/gateway-log?lines=${count}`),
  };
  const own = $derived<Source[]>([{ value: GATEWAY, label: 'Gateway', kind: 'Service' }, ...[
    ['cirrusux-agent', 'Agent', true],
    ['cirrusux-dockerfilter', 'Container filter', true],
    ['cirrusux-backup', 'Backup', has('backup')],
    ['cirrusux-av-scan', 'Virus scan', has('av')],
    ['cirrusux-idle', 'Sleep and wake', has('sleep')],
  ].filter((u) => u[2]).map(([u, label]) => ({ value: `unit:${u}.service`, label: String(label), kind: 'Service' })),
    { value: REPORTS, label: 'Model reports', kind: 'Reports' }, { value: USE, label: 'Model use', kind: 'History' }]);
  const groups = $derived([{ name: 'Apps', list: apps }, { name: 'CirrusUX', list: own }].filter((g) => g.list.length));
  const sources = $derived([...apps, ...own]);

  let source = $state('');
  let count = $state(200);
  let lines = $state<string[]>([]);
  let fetched = $state<Date | null>(null);
  let loading = $state(false);
  let picked = $state<Set<number>>(new Set());
  let followUntil = $state(0);
  let timer: ReturnType<typeof setInterval> | undefined;

  $effect(() => {
    // #/logs/<container or app> opens on it, from the Installed page's menu.
    const want = decodeURIComponent(ui.sub);
    const hit = want && sources.find((s) => [`container:${want}`, `unit:cirrusux-${want}.service`, `unit:${want}`, want].includes(s.value));
    if (hit) untrack(() => (source = hit.value));
    else if (!untrack(() => source) && sources.length) source = sources[0].value;
  });

  const mayExplain = $derived(!mode.live || (mode.assistant.enabled && mode.assistant.logs));
  const awake = $derived(!mode.live || power.state === 'awake');

  /** Everything but what the gateway keeps is read from the server itself. */
  const readable = $derived(awake || source in kept);

  // Another size means asking again.
  $effect(() => {
    void count;
    untrack(() => {
      if (fetched) void load();
    });
  });

  async function load() {
    if (!source) return;
    const asked = source;
    loading = true;
    if (!mode.live) {
      lines = demoLines(source);
    } else if (source in kept) {
      try {
        const list = await kept[source]();
        if (asked !== source) return;
        lines = list;
      } catch (e) {
        if (asked !== source) return;
        toast(`Couldn't read the log: ${(e as Error).message}`, 'warn');
      }
    } else {
      const c = await sendAction({ action: 'logs', args: { source, lines: String(count) } }, 'Logs', true);
      if (asked !== source) return; // the person has moved on to another source
      if (c?.state === 'done') lines = (c.output ?? []).map(plainLine);
      else if (c) toast(`Couldn't read the logs: ${c.error ?? 'no answer'}`, 'warn');
    }
    fetched = new Date();
    picked = new Set();
    loading = false;
  }

  function follow() {
    if (followUntil) return stop();
    followUntil = Date.now() + 5 * 60_000;
    void load();
    timer = setInterval(() => {
      if (Date.now() > followUntil || !readable) return stop();
      if (!loading) void load();
    }, 5000);
  }
  function stop() {
    clearInterval(timer);
    followUntil = 0;
  }
  onDestroy(stop);
  // Following stops when the server leaves 'awake': there's nothing to read.
  $effect(() => {
    if (!readable) stop();
  });
  $effect(() => {
    void source;
    untrack(() => {
      stop();
      lines = [];
      fetched = null;
      if (source && readable) void load();
    });
  });

  function toggle(i: number) {
    const s = new Set(picked);
    if (s.has(i)) s.delete(i);
    else s.add(i);
    picked = s;
  }

  const current = $derived(sources.find((s) => s.value === source));
  const pickSource = (s: string) => {
    source = s;
    go('logs', s.replace(/^container:/, '').replace(/^unit:/, ''));
  };

  /** How a line reads: a warning, an error, or nothing special. */
  const tone = (l: string) => (/\b(ERR|ERROR|FATAL|CRIT|CRITICAL|PANIC)\b/i.test(l) ? 'bad' : /\b(WRN|WARN|WARNING)\b/i.test(l) ? 'warn' : '');

  function explain() {
    const chosen = lines.filter((_, i) => picked.has(i));
    const label = current?.label ?? source;
    askAssistant(`Explain these log lines from ${label} on ${mode.server}: what they mean, whether anything is wrong, and what to do about it.\n\n${chosen.slice(-80).join('\n')}`);
  }

  function demoLines(src: string): string[] {
    if (src === REPORTS) {
      return [reportLine({ at: '2026-11-01T20:36:10Z', last: '2026-11-01T20:36:10Z', via: 'chat', from: 'qwen3:8b (Ollama)', about: 'containers', summary: 'Jellyfin is listed as healthy but has no ports', details: 'Asked for the containers twice and got an empty port list both times.', times: 1 })];
    }
    if (src === USE) {
      return [useLine({ at: '2026-11-01T20:36:02Z', via: 'chat', model: 'qwen3:8b', conn: 'Ollama', local: true, tokensIn: 2310, tokensOut: 184, ms: 6200, tools: ['containers'] })];
    }
    if (src === GATEWAY) {
      return ['2026/11/01 08:00:01 INFO gateway listening version=0.15.0 addr=127.0.0.1:8064', '2026/11/01 20:36:10 WARN bug reported by a model via=chat from="qwen3:8b (Ollama)" summary="Jellyfin is listed as healthy but has no ports"'];
    }
    if (src.startsWith('unit:cirrusux-backup')) {
      return ['2026-11-01T03:30:53+0000 homeserver systemd[1]: Starting cirrusux-backup.service - CirrusUX system backup...', '2026-11-01T03:31:33+0000 homeserver cirrusux-backup[812]: OK 2.0G homeserver-system-2026-11-01_033053.tar.zst.age', '2026-11-01T03:31:33+0000 homeserver systemd[1]: Finished cirrusux-backup.service - CirrusUX system backup.'];
    }
    return [
      '2026-11-01T20:20:04Z [INF] Jellyfin version: 12.4.0',
      '2026-11-01T20:20:09Z [INF] Startup complete 0:00:05.2',
      '2026-11-01T20:31:12Z [WRN] Slow HTTP response from 192.0.2.23 to /Videos/stream in 0:00:01.4',
      '2026-11-01T20:35:40Z [ERR] Error checking for updates from plugin Trakt: HTTP 420 Enhance Your Calm',
      '2026-11-01T20:38:02Z [INF] Playback stopped reported by app "Android TV" playing "Film". Stopped at 4512000 ms',
    ];
  }
</script>

<div class="c-page">
  <PageHead title="Logs" lede="Select lines to have them explained." />
    <div class="two">
      <nav class="src" aria-label="Log source">
        {#each groups as g (g.name)}
          <h2 class="c-eyebrow">{g.name}</h2>
          <ul>{#each g.list as s (s.value)}<li><button class:on={s.value === source} aria-current={s.value === source ? 'true' : undefined} onclick={() => pickSource(s.value)}>{s.label}</button></li>{/each}</ul>
        {/each}
      </nav>
      <label class="c-field small-src">Logs from
        <select class="c-input" value={source} onchange={(e) => pickSource(e.currentTarget.value)}>
          {#each groups as g (g.name)}<optgroup label={g.name}>{#each g.list as s (s.value)}<option value={s.value}>{s.label}</option>{/each}</optgroup>{/each}
        </select>
      </label>

      {#if !readable}<NeedsServer what="Logs are" />{:else}
      <Card>
        <div class="c-between">
          <h2 class="what">{current?.label ?? 'Nothing to show'}{#if current}<Badge>{current.kind}</Badge>{/if}</h2>
          <div class="c-row">
            <Segmented label="Lines" bind:value={count} options={[{ value: 100, label: '100' }, { value: 200, label: '200' }, { value: 500, label: '500' }]} />
            <Button variant="ghost" label="Refresh" busy={loading} disabled={!source} onclick={load}>{#snippet icon()}<RefreshCw />{/snippet}</Button>
            <Button disabled={!source} aria-pressed={!!followUntil} onclick={follow}>{#snippet icon()}{#if followUntil}<Square />{:else}<Play />{/if}{/snippet}{followUntil ? 'Stop' : 'Follow'}</Button>
          </div>
        </div>
        {#if !lines.length}
          <p class="muted">{loading ? 'Reading the lines…' : fetched ? (source === REPORTS ? 'No bugs reported.' : source === USE ? 'No model used yet.' : 'It has written nothing lately.') : 'Press Refresh to read its latest lines.'}</p>
        {:else}
          <ol class="log" aria-label="Log lines">
            {#each lines as l, i}<li class={tone(l)} class:on={picked.has(i)}><button onclick={() => toggle(i)} aria-pressed={picked.has(i)}>{l}</button></li>{/each}
          </ol>
          <p class="faint c-small">{lines.length} lines{fetched ? `, fetched ${fmtTime(fetched)}` : ''}{followUntil ? `. Following until ${fmtTime(new Date(followUntil))}` : ''}.</p>
          <div class="ask">
            <Sparkles size={16} />
            <p>{#if picked.size && mayExplain}<strong>{picked.size} line{picked.size === 1 ? '' : 's'} selected.</strong> Only {picked.size === 1 ? 'this line is' : 'these are'} sent, with addresses and paths masked.{:else if mode.live && !mode.assistant.enabled}To have lines explained, set up the assistant.{:else if !mayExplain}The assistant may not read logs. To allow it, run setup again from Settings.{:else}Select lines to have them explained. Nothing is sent until you ask.{/if}</p>
            <Button variant="primary" disabled={!picked.size || !mayExplain} onclick={explain}>Explain</Button>
          </div>
        {/if}
      </Card>
      {/if}
    </div>
</div>

<style>
  .two { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: var(--space-4); align-items: start; }
  .src { padding: 14px 12px; border-radius: var(--radius-lg); background: var(--card-bg, var(--surface)); border: 1px solid var(--border); display: flex; flex-direction: column; gap: 6px; }
  .src h2 { padding: 4px 0; }
  .src ul + h2 { margin-top: 10px; }
  .src ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  .src button { width: 100%; min-height: 32px; padding: 6px 10px; border: 0; border-radius: var(--radius-sm); background: none; color: var(--text-muted); font: inherit; font-size: 0.9rem; text-align: left; overflow-wrap: anywhere; }
  .src button:hover { background: var(--hover); color: var(--text); }
  .src button.on { background: var(--accent-soft); color: var(--text); font-weight: 600; }
  .small-src { display: none; }
  .what { display: flex; align-items: center; gap: 10px; font-size: 1.067rem; font-weight: 600; }
  .log { list-style: none; margin: 0; padding: 8px; max-height: 60vh; overflow: auto; border-radius: var(--radius-sm); background: var(--bg); border: 1px solid var(--border); font-family: var(--font-mono); font-size: 0.834rem; }
  .log button { display: block; width: 100%; min-height: 0; text-align: left; padding: 3px 10px; border: 0; border-left: 2px solid transparent; border-radius: 4px; background: none; color: var(--text-muted); font: inherit; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }
  .log button:hover { background: var(--hover); }
  .log .warn button { color: var(--warn); }
  .log .bad button { color: var(--bad); }
  .log li.on button { background: var(--accent-soft); border-left-color: var(--accent); }
  .ask { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; padding: 12px 14px; border-radius: var(--radius); background: var(--surface-2); border: 1px solid var(--border); }
  .ask > :global(svg) { color: var(--accent); flex: none; }
  .ask p { flex: 1 1 220px; font-size: 0.9rem; color: var(--text-muted); }
  .ask strong { color: var(--text); }
  @media (max-width: 899px) { .two { grid-template-columns: minmax(0, 1fr); } .src { display: none; } .small-src { display: flex; } }
</style>
