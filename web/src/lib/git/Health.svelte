<script lang="ts">
  // What the last health check of a repository found, and a button to
  // check it now. The gateway also checks every repository by itself.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import { type Repo } from './api';
  import { confirmGit } from './actions';
  import { codeHref } from './codes';
  import { reload } from './state.svelte';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { ShieldCheck, TriangleAlert } from '../icons';

  let { repo, mayChange }: { repo: Repo; mayChange: boolean } = $props();
  const h = $derived(repo.health);
</script>

<Card title="Health check" subtitle="git reads every object of the repository, so damage on the disk is found early. A repository that passes is tidied. The gateway does this by itself, every week unless set otherwise." tone={h && !h.ok ? 'bad' : undefined}>
  <div class="c-between">
    <div class="c-item">
      {#if !h}
        <span class="muted">Not checked yet. The first check comes within an hour of the gateway starting.</span>
      {:else if h.ok}
        <span><Badge tone="ok">{#snippet icon()}<ShieldCheck />{/snippet}No damage found</Badge></span>
        <span class="muted c-small" title={fmtDayTime(new Date(h.checked))}>Checked {fmtAgo(new Date(h.checked))}{h.tidied ? ' and tidied' : ''}.</span>
      {:else}
        <span><Badge tone="bad">{#snippet icon()}<TriangleAlert />{/snippet}Damage found</Badge></span>
        <span class="muted c-small" title={fmtDayTime(new Date(h.checked))}>Checked {fmtAgo(new Date(h.checked))}. <a href={codeHref('CG-315')}>CG-315</a> says what to do. Keep your clones: one of them may hold what is lost here.</span>
      {/if}
    </div>
    {#if mayChange}<Button onclick={() => confirmGit({ action: 'git_check', args: { name: repo.name } }, reload)}>Check now…</Button>{/if}
  </div>
  {#if h && !h.ok && h.problems?.length}
    <pre class="said">{h.problems.join('\n')}</pre>
  {/if}
</Card>

<style>
  .said { margin: 12px 0 0; padding: 10px 12px; border-radius: 8px; background: var(--neutral-soft); font-family: var(--font-mono); font-size: 0.8rem; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
