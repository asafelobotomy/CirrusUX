<script lang="ts">
  import { onDestroy, tick } from 'svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import StatusDot from '../lib/components/StatusDot.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import { live } from '../lib/state/live.svelte';
  import { power } from '../lib/state/power.svelte';
  import { ui, go } from '../lib/state/ui.svelte';
  import { mode, sleeps } from '../lib/api.svelte';
  import { people } from '../lib/access';
  import { openSession, type Session } from '../lib/terminal';
  import { Clock, Play, ShieldCheck, TriangleAlert, X } from '../lib/icons';

  // #/terminal/<kind>/<user> picks both, e.g. from the File transfer page.
  const [subKind, subUser] = ui.sub.split('/');
  let kind = $state<'ssh' | 'sftp'>(subKind === 'sftp' ? 'sftp' : 'ssh');
  const accounts = $derived(people(live.access).filter((u) => !u.locked));
  let user = $state(subUser || '');
  $effect(() => {
    if (!user && accounts.length) user = accounts[0].name;
  });

  let host = $state<HTMLDivElement>();
  let session = $state<Session | null>(null);
  let status = $state<'idle' | 'connecting' | 'open' | 'ended'>('idle');
  let error = $state('');
  let since = $state(0);
  let tickNow = $state(Date.now());
  $effect(() => {
    if (status !== 'open') return;
    const t = setInterval(() => (tickNow = Date.now()), 30_000);
    return () => clearInterval(t);
  });
  const minutes = $derived(Math.max(0, Math.floor((tickNow - since) / 60_000)));
  const asleep = $derived(mode.live && power.state !== 'awake');

  async function connect() {
    error = '';
    status = 'connecting';
    session?.dispose();
    await tick(); // the terminal's box is shown before xterm measures it
    try {
      session = await openSession(host!, { user, kind }, () => (status = 'ended'));
      status = 'open';
      since = tickNow = Date.now();
      go('terminal', `${kind}/${user}`);
    } catch (e) {
      error = (e as Error).message;
      status = 'idle';
    }
  }

  function disconnect() {
    session?.close();
  }

  onDestroy(() => session?.close(true));
</script>

<div class="c-page">
  <PageHead title="Terminal" lede={status === 'open' ? `${kind === 'sftp' ? 'File commands' : 'A shell'} on ${mode.server} as ${user}, over SSH. Leaving this page ends the session.` : `A shell on ${mode.server}, over SSH, as one of its own accounts.`}>
    {#snippet actions()}{#if status === 'open'}<Button onclick={disconnect}>{#snippet icon()}<X />{/snippet}End session</Button>{/if}{/snippet}
  </PageHead>

  {#if !mode.live}
    <Card><p class="muted">The terminal needs a gateway: in the demo there's no server to connect to.</p></Card>
  {:else if asleep && status !== 'open'}
    <NeedsServer what="A shell is" />
  {/if}
  {#if mode.live && (!asleep || status !== 'idle')}
    <Card>
      <div class="c-between">
        <div class="c-row">
          {#if status === 'open' || status === 'connecting'}
            <strong class="mono">{user} · {kind === 'sftp' ? 'files' : 'shell'}</strong>
          {:else}
            <Segmented label="Session" bind:value={kind} options={[{ value: 'ssh', label: 'Shell' }, { value: 'sftp', label: 'Files (sftp)' }]} />
            <label class="who"><span>as</span>
              {#if accounts.length}
                <select class="c-input" bind:value={user}>{#each accounts as a (a.name)}<option value={a.name}>{a.name}</option>{/each}</select>
              {:else}
                <input class="c-input mono" bind:value={user} placeholder="login name" autocomplete="username" autocapitalize="none" spellcheck="false" />
              {/if}
            </label>
          {/if}
        </div>
        {#if status === 'open'}
          <span class="c-row muted c-small"><StatusDot tone="ok" />{minutes ? `Connected for ${minutes} min` : 'Connected'}{sleeps() ? ` · using it keeps ${mode.server} awake` : ''}</span>
        {:else}
          <Button variant="primary" disabled={!user || status === 'connecting' || asleep} onclick={connect}>
            {#snippet icon()}<Play />{/snippet}{status === 'connecting' ? 'Connecting…' : status === 'ended' ? 'Connect again' : 'Connect'}
          </Button>
        {/if}
      </div>
      {#if error}<p class="c-bad c-small" role="alert">{error}</p>{/if}
      <div class="term" class:on={status !== 'idle'} bind:this={host}></div>
    </Card>
  {/if}
  <div class="c-grid" style="--min: 240px">
    <p class="c-note"><span class="c-ok"><ShieldCheck size={15} /></span>This is OpenSSH, run by {mode.gateway}. {mode.server} signs you in as for any SSH client: with the panel's key if the account allows it, else its password and one-time code.</p>
    <p class="c-note"><span class="c-warn"><TriangleAlert size={15} /></span>Everything you type goes to the server as it is. Commands here aren't confirmed or undone. Opening and closing a session is written down in Activity.</p>
    <p class="c-note"><Clock />The first connection asks you to check the server's host key. A session closes after 30 quiet minutes, and after 12 hours whatever it is doing.</p>
  </div>
</div>

<style>
  .who { display: flex; gap: 8px; align-items: center; color: var(--text-muted); }
  .who input { max-width: 180px; }
  .term { display: none; height: min(66dvh, 640px); padding: 10px; border-radius: var(--radius-sm); border: 1px solid var(--border); background: #0b0d12; overflow: hidden; }
  .term.on { display: block; }
</style>
