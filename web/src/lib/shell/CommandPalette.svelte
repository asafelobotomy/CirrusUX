<script lang="ts">
  import { can, has, mode, sleeps } from '../api.svelte';
  import type { Component } from 'svelte';
  import * as I from '../icons';
  import { crumbs, NAV, shown } from './nav';
  import { go, ui } from '../state/ui.svelte';
  import { agentCan, live } from '../state/live.svelte';
  import { fmtDayTime } from '../time.svelte';
  import { power } from '../state/power.svelte';
  import { allThemes, settings } from '../state/settings.svelte';
  import { boards } from '../state/layout.svelte';
  import { confirmAllowSleep, confirmBackup, confirmContainer, confirmSelfRollback, confirmSleepNow, confirmStayAwake, confirmWake } from '../state/actions';
  import { askAssistant } from '../state/assistant.svelte';

  type Group = 'Do' | 'Go to' | 'Look' | 'Ask';
  /** more: words that find it besides its label and second line. */
  interface Cmd { id: string; label: string; group: Group; icon: Component; detail: string; more?: string; run: () => void }
  const ASKS = 'Asks you to confirm first';

  let q = $state('');
  let sel = $state(0);
  let dlg: HTMLDialogElement;
  let input: HTMLInputElement;

  const commands = $derived.by((): Cmd[] => {
    const awake = power.state === 'awake';
    const list: Cmd[] = [];
    const act = (id: string, label: string, icon: Component, run: () => void, more = '') => list.push({ id, label, group: 'Do', icon, detail: ASKS, more, run });
    if (power.state === 'asleep' && mode.wake) act('wake', `Wake ${mode.server}`, I.Sun, () => confirmWake(), 'power on start');
    if (awake) {
      // Only what this server has and this person may do.
      if (has('backup') && agentCan('backup_run')) act('backup', 'Back up now', I.Play, () => confirmBackup(), 'run backup');
      if (sleeps() && has('stay-awake') && agentCan('stay_awake')) {
        act('stay30', 'Keep it awake for 30 min', I.Coffee, () => confirmStayAwake(30), 'stay awake');
        act('stay120', 'Keep it awake for 2 hours', I.Coffee, () => confirmStayAwake(120), 'stay awake');
        act('allow', 'Let it sleep again', I.Moon, () => confirmAllowSleep(), 'allow sleep');
      }
      if (sleeps() && agentCan('sleep_now')) act('sleep', 'Put it to sleep now', I.Moon, () => confirmSleepNow(), 'sleep power');
      for (const c of live.containers) {
        const off = c.health === 'exited';
        if (agentCan(off ? 'container_start' : 'container_restart')) act('r-' + c.id, `${off ? 'Start' : 'Restart'} ${c.app}`, off ? I.Play : I.RotateCcw, () => confirmContainer(c.id, off ? 'start' : 'restart'), `container ${c.name}`);
      }
      if (live.install?.previous && agentCan('self_rollback')) act('rollback', `Go back to CirrusUX ${live.install.previous}`, I.RotateCcw, () => confirmSelfRollback('server'), 'rollback version');
    }
    for (const g of NAV) for (const n of g.items.filter(shown)) list.push({ id: 'go-' + n.route, label: n.label, group: 'Go to', icon: n.icon, detail: g.title || 'The first page', run: () => go(n.route) });
    for (const r of ['git-profile', 'my-sign-in'] as const) {
      const c = crumbs(r);
      if (r === 'my-sign-in' || (mode.git && can('code', 'look'))) list.push({ id: 'go-' + r, label: c.at(-1)!.label, group: 'Go to', icon: I.User, detail: c.at(-2)?.label ?? '', run: () => go(r) });
    }
    for (const b of boards.list) list.push({ id: 'b-' + b.id, label: b.name, group: 'Go to', icon: I.LayoutDashboard, detail: 'A board of yours', run: () => { boards.active = b.id; go('home'); } });
    list.push({ id: 'edit', label: 'Edit the Home page', group: 'Look', icon: I.Pencil, detail: 'Choose what it shows, and in what order', run: () => { go('home'); ui.editLayout = true; } });
    for (const t of allThemes()) list.push({ id: 't-' + t.id, label: `Use the ${t.name} theme`, group: 'Look', icon: t.scheme === 'dark' ? I.Moon : I.Sun, detail: t.scheme === 'dark' ? 'Dark' : 'Light', more: 'appearance colour', run: () => { settings.followSystem = false; settings.themeId = t.id; } });
    return list;
  });

  const filtered = $derived.by(() => {
    const words = q.toLowerCase().split(/\s+/).filter(Boolean);
    const has = (text: string) => words.every((w) => text.toLowerCase().includes(w));
    const hits = commands.filter((c) => has(`${c.label} ${c.group === 'Do' ? '' : c.detail} ${c.more ?? ''}`)).slice(0, 40);
    if (!q.trim()) return hits;
    // The latest changes that match sit with the pages.
    const changes = live.changelog.filter((e) => has(e.what)).slice(0, 3)
      .map((e, i): Cmd => ({ id: `c-${i}`, label: `Activity: ${e.what}`, group: 'Go to', icon: I.History, detail: fmtDayTime(e.at), run: () => go('activity') }));
    const at = hits.filter((c) => c.group === 'Do' || c.group === 'Go to').length;
    hits.splice(at, 0, ...changes);
    hits.push({ id: 'assistant', label: `Ask the assistant: “${q.trim()}”`, group: 'Ask', icon: I.Sparkles, detail: 'It answers from summaries, with addresses masked', run: () => askAssistant(q.trim()) });
    return hits;
  });

  $effect(() => {
    if (ui.paletteOpen && !dlg.open) { q = ''; sel = 0; dlg.showModal(); input.focus(); }
    if (!ui.paletteOpen && dlg.open) dlg.close();
  });
  $effect(() => { q; sel = 0; });

  function run(c: Cmd) {
    ui.paletteOpen = false;
    c.run();
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') { sel = Math.min(filtered.length - 1, sel + 1); e.preventDefault(); }
    else if (e.key === 'ArrowUp') { sel = Math.max(0, sel - 1); e.preventDefault(); }
    else if (e.key === 'Enter' && filtered[sel]) { run(filtered[sel]); e.preventDefault(); }
    else return;
    queueMicrotask(() => dlg.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }));
  }

  function globalKey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      ui.paletteOpen = !ui.paletteOpen;
    }
  }
</script>

<svelte:window onkeydown={globalKey} />

<dialog bind:this={dlg} onclose={() => (ui.paletteOpen = false)} onclick={(e) => e.target === dlg && (ui.paletteOpen = false)} aria-label="Search or do something">
  <div class="box">
    <div class="in">
      <I.Search size={18} />
      <input
        bind:this={input} bind:value={q} onkeydown={key}
        placeholder="Search, or say what to do"
        role="combobox" aria-expanded="true" aria-controls="cmd-list" aria-activedescendant={filtered[sel] ? 'cmd-' + filtered[sel].id : undefined}
      />
      <kbd>Esc</kbd>
    </div>
    <ul id="cmd-list" role="listbox">
      {#each filtered as c, i (c.id)}
        {@const Icon = c.icon}
        {#if i === 0 || filtered[i - 1].group !== c.group}<li class="grp" role="presentation">{c.group}</li>{/if}
        <li id="cmd-{c.id}" role="option" aria-selected={i === sel} class:sel={i === sel} onpointermove={() => (sel = i)} onclick={() => run(c)} onkeydown={() => {}}>
          <span class="ic"><Icon size={16} /></span>
          <span class="lbl"><span class="c-trim">{c.label}</span><span class="c-trim">{c.detail}</span></span>
          {#if i === sel}<kbd>Enter</kbd>{/if}
        </li>
      {:else}
        <li class="empty muted">Nothing found.</li>
      {/each}
    </ul>
    <footer class="muted"><span><kbd>↑</kbd><kbd>↓</kbd> to move</span><span><kbd>Enter</kbd> to choose</span><span>Works on every page</span></footer>
  </div>
</dialog>

<style>
  dialog {
    width: min(620px, calc(100vw - 24px)); margin: 12vh auto auto; padding: 0;
    border: 1px solid var(--border-strong); border-radius: var(--radius-lg);
    background: var(--surface); color: var(--text); box-shadow: 0 40px 100px -30px rgb(0 0 0 / 0.7);
  }
  dialog[open] { animation: pop var(--dur-2) var(--ease); }
  dialog::backdrop { background: rgb(5 6 10 / 0.5); backdrop-filter: blur(3px); }
  @keyframes pop { from { opacity: 0; transform: translateY(-6px) scale(0.985); } }
  .box { display: flex; flex-direction: column; max-height: min(560px, 76dvh); }
  .in { display: flex; align-items: center; gap: 10px; padding: 0 16px; height: 56px; border-bottom: 1px solid var(--border); color: var(--text-faint); }
  .in input { flex: 1; border: 0; background: transparent; outline: none; font-size: 1.02rem; color: var(--text); }
  ul { list-style: none; margin: 0; padding: 6px; overflow: auto; }
  .grp { padding: 10px 10px 4px; font-size: 0.767rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.08em; color: var(--text-faint); }
  li[role='option'] { display: flex; align-items: center; gap: 14px; min-height: 52px; padding: 7px 12px; border-radius: var(--radius-sm); cursor: pointer; }
  li.sel { background: var(--accent-soft); }
  .ic { color: var(--text-muted); display: inline-flex; }
  .sel .ic { color: var(--accent); }
  .lbl { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; }
  .lbl > :first-child { font-weight: 600; }
  .lbl > :last-child { font-size: 0.867rem; color: var(--text-muted); }
  .empty { padding: 16px; }
  footer { display: flex; gap: 16px; padding: 8px 14px; border-top: 1px solid var(--border); font-size: 0.834rem; }
  footer span:last-child { margin-left: auto; }
  kbd { font-family: var(--font-mono); font-size: 0.767rem; padding: 2px 6px; margin-right: 2px; border: 1px solid var(--border-strong); border-radius: 4px; }
  @media (max-width: 639px) { footer { display: none; } dialog { margin-top: 8vh; } }
</style>
