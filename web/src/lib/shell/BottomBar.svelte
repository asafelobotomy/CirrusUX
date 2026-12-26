<script lang="ts">
  // The phone's bar: the four places people go, and More for every page.
  import { ui, type Route } from '../state/ui.svelte';
  import { ALL_NAV, navRoute, NAV, shown, visibleNav } from './nav';
  import { countFor } from '../needs';
  import { GitBranch, House, Menu, Package, Search, Server } from '../icons';

  const on = $derived(navRoute(ui.route));
  const group = (title: string) => NAV.find((g) => g.title === title)!.items;
  const first = (title: string): Route | undefined => group(title).find(shown)?.route;
  const tabs = $derived(
    [
      { label: 'Home', icon: House, route: 'home' as Route, lit: on === 'home' },
      { label: 'Apps', icon: Package, route: first('Apps'), lit: group('Apps').some((n) => n.route === on) },
      { label: 'Code', icon: GitBranch, route: first('Code'), lit: group('Code').some((n) => n.route === on) },
      { label: 'Server', icon: Server, route: first('Server'), lit: group('Server').some((n) => n.route === on) },
    ].filter((t) => t.route),
  );
  const lit = $derived(tabs.some((t) => t.lit));

  let sheet = $state<HTMLDialogElement>();
  $effect(() => {
    if (ui.menuOpen && !sheet?.open) sheet?.showModal();
    if (!ui.menuOpen && sheet?.open) sheet.close();
  });
  const here = $derived(ALL_NAV.find((n) => n.route === on)?.route);
</script>

<nav class="bb" aria-label="Main" style="--n: {tabs.length + 1}">
  {#each tabs as t (t.label)}
    {@const Icon = t.icon}
    <a href="#/{t.route}" class:on={t.lit} aria-current={t.lit ? 'page' : undefined}><Icon size={21} /><span>{t.label}</span></a>
  {/each}
  <button class:on={!lit} onclick={() => (ui.menuOpen = true)} aria-haspopup="dialog"><Menu size={21} /><span>More</span></button>
</nav>

<dialog bind:this={sheet} aria-label="All pages" onclose={() => (ui.menuOpen = false)} onclick={(e) => e.target === sheet && (ui.menuOpen = false)}>
  <div class="sheet">
    <span class="grip" aria-hidden="true"></span>
    <button class="find" onclick={() => { ui.menuOpen = false; ui.paletteOpen = true; }}><Search size={16} />Search or do something</button>
    {#each visibleNav().filter((g) => g.title) as g (g.title)}
      <section>
        <span class="c-eyebrow">{g.title}</span>
        <ul>
          {#each g.items as n (n.route)}
            {@const Icon = n.icon}
            {@const count = countFor(n.route)}
            <li><a href="#/{n.route}" class:here={here === n.route} onclick={() => (ui.menuOpen = false)}><Icon size={17} />{n.label}{#if count}<b>{count}</b>{/if}</a></li>
          {/each}
        </ul>
      </section>
    {/each}
  </div>
</dialog>

<style>
  .bb {
    position: fixed; z-index: 30; left: 0; right: 0; bottom: 0; display: grid; grid-template-columns: repeat(var(--n), 1fr);
    padding: 6px 8px calc(8px + env(safe-area-inset-bottom)); background: var(--surface); border-top: 1px solid var(--border);
  }
  .bb a, .bb button {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 4px; min-height: 48px;
    border: 0; background: transparent; color: var(--text-muted); font-size: 0.767rem; font-weight: 600;
  }
  .bb a:hover { text-decoration: none; }
  .bb .on { color: var(--accent); }
  dialog {
    width: 100%; max-width: 100%; max-height: 82dvh; margin: auto 0 0; padding: 0; color: var(--text); background: var(--surface);
    border: 1px solid var(--border-strong); border-bottom: 0; border-radius: 22px 22px 0 0;
  }
  dialog[open] { animation: up var(--dur-2) var(--ease); }
  dialog::backdrop { background: rgb(5 6 10 / 0.6); }
  @keyframes up { from { transform: translateY(24px); opacity: 0; } }
  .sheet { display: flex; flex-direction: column; gap: 16px; padding: 10px 16px calc(20px + env(safe-area-inset-bottom)); }
  .grip { align-self: center; width: 40px; height: 4px; border-radius: 999px; background: var(--border-strong); }
  .find { display: flex; align-items: center; gap: 10px; min-height: 48px; padding: 0 14px; border-radius: 14px; border: 1px solid var(--border-strong); background: var(--bg); color: var(--text-muted); }
  section { display: flex; flex-direction: column; gap: 8px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  li a { display: flex; align-items: center; gap: 11px; min-height: 46px; padding: 0 12px; border-radius: 12px; background: var(--surface-2); color: var(--text); font-weight: 500; }
  li a :global(svg) { color: var(--text-muted); flex: none; }
  li a.here { background: var(--accent-soft); }
  li a.here :global(svg) { color: var(--accent); }
  b { margin-left: auto; padding: 1px 7px; border-radius: 999px; font-size: 0.767rem; color: var(--warn); background: var(--warn-soft); }
</style>
