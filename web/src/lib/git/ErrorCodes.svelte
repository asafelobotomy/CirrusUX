<script lang="ts">
  // What an error code means and what to do about it, or the list of all.
  import codes from 'virtual:git-codes';
  import Card from '../components/Card.svelte';
  import PageHead from '../components/PageHead.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import { useCrumbs } from '../shell/crumbs.svelte';
  import Button from '../components/Button.svelte';
  import { mode } from '../api.svelte';
  import { toast } from '../state/ui.svelte';
  import { Copy } from '../icons';
  import { codeHref, grouped, reportText } from './codes';

  let { code }: { code: string } = $props();
  const one = $derived(codes.find((c) => c.code === code));

  useCrumbs(() => [{ label: 'Error codes', href: codeHref() }, ...(one ? [{ label: one.code }] : [])]);

  async function copy() {
    if (!one) return;
    try {
      await navigator.clipboard.writeText(reportText(one, mode.version || __CIRRUSUX_VERSION__));
      toast('Copied', 'ok');
    } catch {
      toast("Couldn't copy: select the text and copy it yourself", 'warn');
    }
  }
</script>

<div class="c-page">
  <PageHead title="What an error code means" lede="Git shows these codes at the end of a message. Each one has a plain explanation and a next step." />
  {#if code && !one}<p class="c-warn">There's no code {code} in this version. These are the ones there are.</p>{/if}
  <div class="two" class:one={!!one}>
    <nav class="list" aria-label="Error codes">
      {#each grouped(codes) as g (g.title)}
        <h2 class="c-eyebrow">{g.title}</h2>
        <ul>{#each g.codes as c (c.code)}<li><a href={codeHref(c.code)} class:on={c.code === code} aria-current={c.code === code ? 'page' : undefined}><code>{c.code}</code><span>{c.title}</span></a></li>{/each}</ul>
      {/each}
    </nav>
    {#if one}
      <div class="c-stack about">
        <Card>
          <div class="c-between"><span class="tag">{one.code}</span><Button size="sm" onclick={copy}>{#snippet icon()}<Copy />{/snippet}Copy for a report</Button></div>
          <h2 class="c-state">{one.title}</h2>
          <div class="c-tight"><h3 class="c-eyebrow">Why it happens</h3><p>{one.cause}</p></div>
          <div class="c-tight"><h3 class="c-eyebrow">What to do</h3><p>{one.fix}</p></div>
          <div><Button variant="primary" onclick={() => (location.hash = '#/git')}>Open repositories</Button></div>
        </Card>
        {#if one.code !== 'CG-101'}<!-- never logged: git gets it before every sign-in -->
          <Card title="Each time it happened here" subtitle="Run this on {mode.gateway}, which writes every one down.">
            <CodeLine text="journalctl -u cirrusux-gateway | grep {one.code}" label="Copy the command" />
          </Card>
        {/if}
        <a class="c-link back" href={codeHref()}>All {codes.length} codes</a>
      </div>
    {:else}
      <Card><p class="muted">Pick a code to see why it happens and what to do.</p></Card>
    {/if}
  </div>
</div>

<style>
  .two { display: grid; grid-template-columns: 330px minmax(0, 1fr); gap: var(--space-4); align-items: start; }
  .list { padding: 16px; border-radius: var(--radius-lg); background: var(--card-bg, var(--surface)); border: 1px solid var(--border); }
  @media (min-width: 900px) { .one .list { position: sticky; top: 80px; max-height: calc(100dvh - 104px); overflow: auto; } }
  .list ul { list-style: none; margin: 6px 0 18px; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  .list ul:last-child { margin-bottom: 0; }
  .list a { display: flex; gap: 12px; padding: 7px 10px; border-radius: var(--radius-sm); color: var(--text-muted); text-decoration: none; font-size: 0.9rem; line-height: 1.4; }
  .list a:hover { background: var(--hover); color: var(--text); } .list a.on { background: var(--accent-soft); color: var(--text); }
  .list code { flex: none; color: var(--accent); line-height: inherit; }
  .about p { overflow-wrap: anywhere; max-width: 70ch; }
  .tag { padding: 4px 10px; border-radius: 8px; background: var(--accent-soft); color: var(--accent); font-family: var(--font-mono); font-size: 0.867rem; font-weight: 600; }
  .back { display: none; }
  @media (max-width: 899px) { .two { grid-template-columns: minmax(0, 1fr); } .one .list { display: none; } .back { display: inline; } }
</style>
