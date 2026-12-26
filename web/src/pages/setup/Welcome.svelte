<script lang="ts">
  import Head from './Head.svelte';
  import Note from './Note.svelte';
  import Card from '../../lib/components/Card.svelte';
  import { mode } from '../../lib/api.svelte';
  import { refreshSetup, wizard } from '../../lib/setup/wizard.svelte';
  import { Check, LayoutGrid, Minus, Palette, Server, Users } from '../../lib/icons';

  const v = $derived(wizard.view!);
  const h = $derived(v.server);
  const again = $derived(v.state === 'done');

  // The server's first report can take a minute.
  $effect(() => {
    if (h) return;
    const t = setInterval(() => void refreshSetup(), 4000);
    return () => clearInterval(t);
  });

  const TERMINAL = 'Set in the terminal';
  const rows = $derived(h?.managed ? [
    { name: 'Time zone', value: h.tz || mode.tz, mono: true, on: true },
    { name: 'Who may open this panel', value: v.tailscale.on ? 'People you let in, through Tailscale' : 'Your home network, with a password', on: true },
    h.backups ? { name: 'Backups are encrypted', value: h.keyEnd ? `With your age key ending …${h.keyEnd}` : 'With your age key', on: true } : { name: 'Backups', value: 'Not set up. They need a key to encrypt with, made in the terminal.', on: false },
    h.firewall ? { name: 'Firewall', value: `Only your home network${v.tailscale.on ? ' and your tailnet' : ''} can reach ${mode.server}`, on: true } : { name: 'Firewall', value: 'Not set up', on: false },
    ...(h.mediaRoots?.length ? [{ name: h.mediaRoots.length > 1 ? 'Media folders' : 'Media folder', value: h.mediaRoots.join(', '), mono: true, on: true }] : []),
  ] : []);

  const LEFT = [
    { icon: Palette, name: 'Preferences.', text: 'How the panel looks and what the assistant may see.' },
    { icon: Users, name: 'People.', text: 'Accounts for the others, what each may do, and how they sign in.' },
    { icon: Server, name: 'Server.', text: 'When it sleeps, backs up and checks for updates.' },
    { icon: LayoutGrid, name: 'Pages and apps.', text: 'Which parts of CirrusUX to turn on, and a first app or two.' },
  ];
</script>

{#if h}
  <Head title={again ? `Set up ${mode.server} again` : `Welcome. ${mode.server} is connected.`}
    lede={again ? 'Every answer starts from how things are now. Change what you like and leave the rest.' : 'CirrusUX is installed and the panel can reach your server. A few choices are left before you start using it.'} />
{:else}
  <Head title="Welcome. Waiting for {mode.server}." lede="CirrusUX is installed. The panel is waiting for the server's first report, which can take a minute. You can start already." />
{/if}

{#if h && !h.managed}
  <Note title="{mode.server} wasn't set up with cirrusux-setup init" tone="warn">
    <span>Its schedules and optional pages are changed in the terminal. Your preferences, people and apps can be set up here.</span>
  </Note>
{/if}
{#if rows.length}
  <Card title="Already done" subtitle="These were answered when CirrusUX was installed in the terminal, so they aren't asked again.">
    <ul class="c-list">
      {#each rows as r (r.name)}
        <li>
          <span class="mark" class:off={!r.on} aria-hidden="true">{#if r.on}<Check size={14} strokeWidth={2.5} />{:else}<Minus size={14} />{/if}</span>
          <div class="c-item"><span>{r.name}</span><span class:mono={r.mono}>{r.value}</span></div>
          {#if r.on}<span class="from faint c-small">{TERMINAL}</span>{/if}
        </li>
      {/each}
    </ul>
  </Card>
{/if}

<Card title="What's left" subtitle="Four short steps, then a last look. Each can be skipped, and changed later.">
  <div class="c-grid">
    {#each LEFT as l (l.name)}
      <p class="c-note"><l.icon /><span><strong>{l.name}</strong> {l.text}</span></p>
    {/each}
  </div>
</Card>

<style>
  .mark { flex: none; width: 28px; height: 28px; border-radius: 50%; display: inline-grid; place-items: center; background: var(--ok-soft); color: var(--ok); }
  .mark.off { background: var(--neutral-soft); color: var(--text-faint); }
  .c-note :global(svg) { color: var(--accent); }
  .c-note strong { color: var(--text); }
  @media (max-width: 639px) { .from { display: none; } }
</style>
