<script lang="ts">
  import Head from './Head.svelte';
  import Note from './Note.svelte';
  import Card from '../../lib/components/Card.svelte';
  import { mode } from '../../lib/api.svelte';
  import { refreshSetup, wizard } from '../../lib/setup/wizard.svelte';
  import { serverTopics } from '../../lib/setup/plan';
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
    // Once the owner has an account, the home network password is off: that isn't the terminal's doing.
    wizard.mine?.account && mode.local && !v.tailscale.on
      ? { name: 'Who may open this panel', value: 'You, with your own sign-in', on: true, here: true }
      : { name: 'Who may open this panel', value: v.tailscale.on ? 'You, through Tailscale' : 'Your home network, with the home network password', on: true },
    h.backups ? { name: 'Backups are encrypted', value: h.keyEnd ? `With your age key ending …${h.keyEnd}` : 'With your age key', on: true } : { name: 'Backups', value: 'Not set up. Make a key in the terminal first.', on: false },
    h.firewall ? { name: 'Firewall', value: `Only your home network${v.tailscale.on ? ' and your tailnet' : ''} can reach ${mode.server}`, on: true } : { name: 'Firewall', value: 'Not set up', on: false },
    ...(h.mediaRoots?.length ? [{ name: h.mediaRoots.length > 1 ? 'Media folders' : 'Media folder', value: h.mediaRoots.join(', '), mono: true, on: true }] : []),
  ] : []);

  const LEFT = $derived([
    { icon: Palette, name: 'Preferences.', text: 'Look and assistant.' },
    { icon: Users, name: 'Your sign-in.', text: 'Tailscale, password and codes.' },
    { icon: Server, name: 'Server.', text: `${serverTopics(h, 'update checks')}.` },
    { icon: LayoutGrid, name: 'Pages and apps.', text: 'Optional pages and first apps.' },
  ]);
</script>

{#if h}
  <Head title={again ? `Set up ${mode.server} again` : `Welcome. ${mode.server} is connected.`}
    lede={again ? 'Change what you like and leave the rest.' : 'A few choices are left.'} />
{:else}
  <Head title="Welcome. Waiting for {mode.server}." lede="Its first report can take a minute. You can start now." />
{/if}

{#if h && !h.managed}
  <Note title="{mode.server} wasn't set up with cirrusux-setup init" tone="warn">
    <span>Change its schedules and optional pages in the terminal. Do the rest here.</span>
  </Note>
{/if}
{#if rows.length}
  <Card title="Already done" subtitle="Set when CirrusUX was installed.">
    <ul class="c-list">
      {#each rows as r (r.name)}
        <li>
          <span class="mark" class:off={!r.on} aria-hidden="true">{#if r.on}<Check size={14} strokeWidth={2.5} />{:else}<Minus size={14} />{/if}</span>
          <div class="c-item"><span>{r.name}</span><span class:mono={r.mono}>{r.value}</span></div>
          {#if r.on}<span class="from faint c-small">{'here' in r ? 'Set in the panel' : TERMINAL}</span>{/if}
        </li>
      {/each}
    </ul>
  </Card>
{/if}

<Card title="What's left" subtitle="Four short steps. You can skip any of them.">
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
