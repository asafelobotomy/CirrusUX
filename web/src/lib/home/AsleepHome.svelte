<script lang="ts">
  // Home while the server sleeps: wake it, what still works, and what is
  // waiting for the next wake.
  import { onMount } from 'svelte';
  import type { Component } from 'svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { Archive, Clock, GitBranch, Hammer, History, Moon, RefreshCw, ShieldCheck, Store, Sun, TriangleAlert } from '../icons';
  import { has, mode } from '../api.svelte';
  import { tilesFor } from '../apps';
  import { live } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { store } from '../state/store.svelte';
  import { confirmWake } from '../state/actions';
  import { clock, fmtAgo, fmtDayTime, fmtDuration, fmtTime } from '../time.svelte';
  import { allBuilds, loadAllBuilds } from '../git/allBuilds.svelte';
  import { go, ui } from '../state/ui.svelte';
  import { unitName } from './words';

  const reported = $derived(power.lastSnapshot.getTime() > 0);
  onMount(() => {
    if (mode.git) void loadAllBuilds();
  });

  const works = $derived<{ icon: Component; title: string; text: string }[]>([
    ...(mode.git ? [{ icon: GitBranch, title: 'Git pushes and pulls', text: `Repositories live on ${mode.gateway}.` }] : []),
    { icon: History, title: 'Activity and settings', text: 'You can read and change them.' },
    ...(has('apps') ? [{ icon: Store, title: 'Browsing CirrusStore', text: 'Installing waits for a wake.' }] : []),
    { icon: RefreshCw, title: 'Checking for updates', text: `${mode.gateway} asks for them.` },
  ]);
  const queued = $derived(allBuilds.runs.filter((r) => r.state === 'queued').slice(0, 4));
  const tiles = $derived(tilesFor(live.containers, store.installed, store.catalogue).length);
  const awakeOnly = $derived([
    ...(tiles ? [{ label: tiles === 1 ? 'Your app' : `Your ${tiles} apps`, route: 'installed' as const }] : []),
    ...(has('files') ? [{ label: 'Files', route: 'file-manager' as const }] : []),
    ...(has('storage') ? [{ label: 'Measuring storage', route: 'storage' as const }] : []),
    { label: 'Logs', route: 'logs' as const },
    ...(mode.terminal ? [{ label: 'Terminal', route: 'terminal' as const }] : []),
    ...(has('access') ? [{ label: 'File transfer', route: 'files' as const }] : []),
  ]);
</script>

<Card tone="sleep">
  <div class="hero" class:phone={ui.device === 'phone'}>
    <span class="orb" aria-hidden="true"><Moon size={36} /></span>
    <div class="c-grow">
      <p class="big">Asleep for {fmtDuration(clock.now - power.since.getTime())}</p>
      <p class="muted">Since {fmtTime(power.since)}. {reported ? `What you see is from its last report, at ${fmtTime(power.lastSnapshot)}.` : `${mode.server} hasn't reported yet, so there is little to show.`}</p>
    </div>
    <div class="wake">
      {#if mode.wake}
        <Button variant="primary" size="lg" onclick={() => confirmWake()}>{#snippet icon()}<Sun />{/snippet}Wake it…</Button>
        <span class="faint c-small">Takes 20 to 30 seconds</span>
      {:else}
        <span class="faint c-small">No wake method is set up on {mode.gateway} (CIRRUS_WAKE).</span>
      {/if}
    </div>
  </div>
  {#if power.notice}<p class="c-note c-warn" role="status"><TriangleAlert />{power.notice}</p>{/if}
</Card>

<Card title="Still works while it sleeps" subtitle="These run on {mode.gateway}, the small machine that is always on.">
  <div class="c-grid" style="--min: 240px">
    {#each works as w (w.title)}
      {@const Icon = w.icon}
      <div class="w"><IconTile tone="ok"><Icon /></IconTile><div class="c-item"><span>{w.title}</span><span>{w.text}</span></div></div>
    {/each}
  </div>
</Card>

<div class="c-grid" style="--min: 340px">
  <Card title="Waiting for the next wake" subtitle="These start by themselves once {mode.server} is awake.">
    {#if queued.length || live.nextWakes.length}
      <ul class="c-list">
        {#each queued as r (r.id)}
          <li>
            <IconTile tone="sleep"><Hammer /></IconTile>
            <div class="c-item"><span>Build for <span class="mono">{r.repo}</span></span><span>On <span class="mono">{r.ref}</span>{r.subject ? `: ${r.subject}` : ''}</span></div>
            <Badge tone="sleep">Queued {fmtAgo(r.at)}</Badge>
          </li>
        {/each}
        {#each live.nextWakes.slice(0, 3) as w (w.unit)}
          <li>
            <IconTile tone="neutral">{#if /backup/i.test(w.unit)}<Archive />{:else if /av|scan/i.test(w.unit)}<ShieldCheck />{:else}<Clock />{/if}</IconTile>
            <div class="c-item"><span class="cap">{unitName(w.unit)}</span><span>Wakes it by itself, then it sleeps again.</span></div>
            <Badge>{#snippet icon()}<Clock />{/snippet}{fmtDayTime(w.at)}</Badge>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted">Nothing is waiting.</p>
    {/if}
  </Card>
  <Card title="Needs it awake" subtitle="These pages say so, and let you wake it first.">
    <div class="chips">{#each awakeOnly as a (a.label)}<button onclick={() => go(a.route)}>{a.label}</button>{/each}</div>
  </Card>
</div>

<style>
  .hero { display: flex; align-items: center; gap: 26px; flex-wrap: wrap; }
  .orb { flex: none; display: grid; place-items: center; width: 84px; height: 84px; border-radius: 50%; color: var(--sleep); background: var(--sleep-soft); box-shadow: 0 0 0 10px color-mix(in oklab, var(--sleep) 7%, transparent); margin: 10px; }
  .hero .c-grow { flex-basis: 280px; display: flex; flex-direction: column; gap: 6px; }
  .big { font-size: 1.6rem; font-weight: 700; letter-spacing: -0.02em; }
  .wake { display: flex; flex-direction: column; align-items: center; gap: 8px; min-width: 220px; }
  .wake :global(.btn) { width: 100%; }
  .phone { flex-direction: column; text-align: center; }
  .phone .c-grow { flex-basis: auto; }
  .phone .wake { width: 100%; }
  .w { display: flex; gap: 12px; align-items: flex-start; }
  .cap::first-letter { text-transform: uppercase; }
  .cap { display: inline-block; }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; }
  .chips button { min-height: 28px; padding: 3px 11px; border: 0; border-radius: 999px; background: var(--neutral-soft); font-size: 0.834rem; font-weight: 600; }
  .chips button:hover { background: var(--press); }
</style>
