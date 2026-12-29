<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import Dialog from '../lib/components/Dialog.svelte';
  import Menu from '../lib/components/Menu.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import NeedsServer from '../lib/components/NeedsServer.svelte';
  import ConnectForm from '../lib/terminal/ConnectForm.svelte';
  import FindBar from '../lib/terminal/FindBar.svelte';
  import KeyRow from '../lib/terminal/KeyRow.svelte';
  import Look from '../lib/terminal/Look.svelte';
  import Saved from '../lib/terminal/Saved.svelte';
  import Tabs from '../lib/terminal/Tabs.svelte';
  import { power } from '../lib/state/power.svelte';
  import { mode, sleeps } from '../lib/api.svelte';
  import { ui } from '../lib/state/ui.svelte';
  import { settings } from '../lib/state/settings.svelte';
  import { again, arrive, current, restore, restyle, scheme, screenOf, select, takeOver, terms } from '../lib/terminal/sessions.svelte';
  import { DO, events, fromAddress, fullScreen, key, paste, saveOutput, view } from '../lib/terminal/page.svelte';
  import { hasPanelKey } from '../lib/terminal/hints';
  import { keysOf } from '../lib/terminal/keys';
  import { live } from '../lib/state/live.svelte';
  import { Bookmark, Download, Eraser, Maximize, Minimize, Play, Search, Settings, X } from '../lib/icons';

  let host = $state<HTMLDivElement>();
  let form = $state<{ kind: 'ssh' | 'sftp'; user: string }>({ kind: 'ssh', user: '' });
  const asleep = $derived(mode.live && power.state !== 'awake');
  const tab = $derived(current());
  // It ended with the panel's key refused, and the account hasn't allowed it.
  const needsKey = $derived(!!tab?.noKey && !hasPanelKey(live.access?.users.find((u) => u.name === tab.user), terms.panelKey));
  const colors = $derived(scheme().theme);
  const keys = $derived(keysOf(settings.terminal.keys));
  const touch = matchMedia('(pointer: coarse)').matches;

  onMount(() => {
    if (!mode.live || !host) return;
    const leave = arrive(host, events);
    void restore().then(() => (form = fromAddress()));
    return () => {
      view.find = view.look = view.saved = false;
      view.asking = null;
      if (view.full) fullScreen(false);
      leave();
    };
  });
  // A changed preference or panel theme reaches the open terminals.
  $effect(() => {
    JSON.stringify([settings.terminal, colors]);
    untrack(restyle);
  });

  const focus = () => screenOf(terms.at)?.term.focus();
  function windowKey(e: KeyboardEvent): void {
    // The terminal has had its own keys already; dialogs keep theirs.
    if (e.defaultPrevented || !mode.live || document.querySelector('dialog[open]') || (e.target as Element).closest?.('.xterm')) return;
    key(e);
  }
  function endFind(): void {
    view.find = false;
    focus();
  }
  const answer = (run?: () => void) => {
    view.asking = null;
    run?.();
    focus();
  };
</script>

<svelte:window onkeydown={windowKey} />
<svelte:document onfullscreenchange={() => { if (!document.fullscreenElement && view.full) fullScreen(false); }} />

<div class="c-page">
  <PageHead title="Terminal" lede="Shells on {mode.server}, over SSH.{sleeps() && tab?.state === 'open' ? ` Using one keeps ${mode.server} awake.` : ''}" />

  {#if !mode.live}
    <Card><p class="muted">The demo has no server to connect to.</p></Card>
  {:else}
    {#if asleep && !terms.tabs.length}<NeedsServer what="A shell is" />{/if}
    <section class="frame" class:full={view.full} class:open={!!tab} style="--term-bg: {colors.background}; --term-fg: {colors.foreground}">
      {#if terms.tabs.length}
        <div class="bar">
          <Tabs onnew={() => select(0)} />
          <div class="tools">
            <Button variant="ghost" size="sm" disabled={!tab} label="Find" title={keys.find} onclick={DO.find}>{#snippet icon()}<Search />{/snippet}</Button>
            <Button variant="ghost" size="sm" label="Saved commands" title={keys.saved} onclick={DO.saved}>{#snippet icon()}<Bookmark />{/snippet}</Button>
            <Button variant="ghost" size="sm" label="Terminal settings" onclick={() => (view.look = true)}>{#snippet icon()}<Settings />{/snippet}</Button>
            <Button variant="ghost" size="sm" label={view.full ? 'Leave full screen' : 'Full screen'} title={keys.full} onclick={DO.full}>{#snippet icon()}{#if view.full}<Minimize />{:else}<Maximize />{/if}{/snippet}</Button>
            {#if tab}<Menu label="More" items={[
              { label: 'Clear', icon: Eraser, run: () => { DO.clear(); focus(); } },
              { label: 'Download output', icon: Download, run: () => { saveOutput(); focus(); } },
              { label: tab.state === 'ended' ? 'Close' : 'End session', icon: X, run: DO.close },
            ]} />{/if}
          </div>
        </div>
      {/if}
      {#if tab?.state === 'lost'}<p class="note" role="status">Connection lost. Reconnecting…</p>
      {:else if tab?.state === 'elsewhere'}<p class="note" role="status">This terminal is open in another window. <Button size="sm" onclick={() => takeOver(tab)}>Use it here</Button></p>
      {:else if tab?.state === 'ended'}<p class="note" role="status"><span>{tab.error || 'The session has ended.'}{#if needsKey} {mode.server} didn't take the panel's key for {tab.user}. Allow it on the <a href="#/accounts">Accounts</a> page: <strong>Allow Terminal</strong>.{/if}</span> <Button size="sm" disabled={asleep} title={asleep ? 'The server is asleep.' : undefined} onclick={() => again(tab)}>{#snippet icon()}<Play />{/snippet}Connect again</Button></p>{/if}
      <div class="box" class:off={!tab} id="term-panel" role="tabpanel" aria-labelledby={tab ? `term-tab-${tab.key}` : undefined}>
        {#if view.find && tab}<FindBar onclose={endFind} />{/if}
        <div class="host" bind:this={host}></div>
      </div>
      {#if tab && (touch || ui.device === 'phone')}<KeyRow />{/if}
      {#if !tab && terms.ready}<ConnectForm bind:kind={form.kind} bind:user={form.user} {asleep} />{/if}
    </section>
  {/if}
</div>

<Look bind:open={view.look} />
<Saved bind:open={view.saved} usable={tab?.state === 'open'} onpick={(t) => { view.saved = false; paste(t); }} />
<Dialog open={!!view.asking} label={view.asking?.title ?? ''}>
  {#if view.asking}
    <div class="ask">
      <h2>{view.asking.title}</h2>
      {#if view.asking.plain}<p>{view.asking.text}</p>{:else}<pre class="mono">{view.asking.text}</pre>{/if}
      <div class="c-row end"><Button onclick={() => answer()}>Cancel</Button><Button variant="primary" onclick={() => answer(view.asking?.run)}>{view.asking.yes}</Button></div>
    </div>
  {/if}
</Dialog>

<style>
  .frame { display: flex; flex-direction: column; min-width: 0; border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--surface); overflow: hidden; }
  .frame.open { height: max(340px, calc(100dvh - 226px)); }
  .frame.full { position: fixed; inset: 0; z-index: 55; height: 100dvh; border: 0; border-radius: 0; padding-bottom: env(safe-area-inset-bottom); }
  .bar { display: flex; align-items: center; justify-content: space-between; gap: 4px 12px; padding: 7px 8px; border-bottom: 1px solid var(--border); }
  .tools { display: flex; align-items: center; gap: 2px; flex: none; }
  .note { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; padding: 8px 14px; border-bottom: 1px solid var(--border); background: var(--surface-2); font-size: 0.867rem; }
  .box { position: relative; flex: 1; min-height: 0; padding: 10px 4px 6px 12px; background: var(--term-bg); color: var(--term-fg); }
  .box.off { display: none; }
  .host { height: 100%; }
  .ask { display: flex; flex-direction: column; gap: 16px; }
  .ask h2 { font-size: 1.1rem; font-weight: 600; }
  .ask pre { margin: 0; max-height: 40dvh; overflow: auto; padding: 12px; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); white-space: pre-wrap; overflow-wrap: anywhere; }
  .end { justify-content: flex-end; }
  @media (max-width: 639px) {
    .bar { flex-wrap: wrap; }
    .tools { margin-left: auto; }
    .frame.open:not(.full) { height: max(340px, calc(100dvh - 290px)); }
  }
</style>
