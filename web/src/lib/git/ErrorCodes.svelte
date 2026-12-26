<script lang="ts">
  // What an error code means and what to do about it, or the list of all.
  import codes from 'virtual:git-codes';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { mode } from '../api.svelte';
  import { toast } from '../state/ui.svelte';
  import { Copy } from '../icons';
  import { codeHref, grouped, reportText } from './codes';

  let { code }: { code: string } = $props();
  const one = $derived(codes.find((c) => c.code === code));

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

<div class="stack">
  <header>
    <a class="faint gx-small back" href={code ? codeHref() : '#/git'}>{code ? 'All error codes' : 'Repositories'}</a>
  </header>
  {#if one}
    <Card title="{one.code}: {one.title}">
      {#snippet actions()}
        <Button size="sm" onclick={copy}>{#snippet icon()}<Copy />{/snippet}Copy for a report</Button>
      {/snippet}
      <div class="text">
        <h3>Why it happens</h3>
        <p>{one.cause}</p>
        <h3>What to do</h3>
        <p>{one.fix}</p>
        {#if one.code !== 'CG-101'}<!-- never logged: git gets it before every sign-in -->
        <h3>In the log</h3>
        <p class="muted">Each time it happened, on the gateway's machine:</p>
        <pre class="gx-code">journalctl -u cirrusux-gateway | grep {one.code}</pre>
        {/if}
      </div>
    </Card>
  {:else}
    {#if code}<p class="gx-warn">There's no code {code} in this version. These are the ones there are.</p>{/if}
    {#each grouped(codes) as g (g.title)}
      <Card title={g.title}>
        <ul class="gx-list">
          {#each g.codes as c (c.code)}
            <li><a class="gx-link gx-grow" href={codeHref(c.code)}><strong class="num">{c.code}</strong><span>{c.title}</span></a></li>
          {/each}
        </ul>
      </Card>
    {/each}
  {/if}
</div>

<style>
  .stack { display: flex; flex-direction: column; gap: var(--space-4); }
  .back { text-decoration: none; }
  .text { display: flex; flex-direction: column; gap: var(--space-2); max-width: 70ch; }
  .text h3 { font-size: 0.95rem; margin-top: var(--space-2); }
  .text p { overflow-wrap: anywhere; }
</style>
