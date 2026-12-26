<script lang="ts">
  import Head from './Head.svelte';
  import Note from './Note.svelte';
  import Invites from './Invites.svelte';
  import Card from '../../lib/components/Card.svelte';
  import Button from '../../lib/components/Button.svelte';
  import IconTile from '../../lib/components/IconTile.svelte';
  import { mode } from '../../lib/api.svelte';
  import { Archive, ChevronRight, CircleCheck, CircleX, Clock, GitBranch, House, Loader } from '../../lib/icons';
  import { nextBackup, openPanel, retrySetup, wizard } from '../../lib/setup/wizard.svelte';

  const v = $derived(wizard.view!);
  const run = $derived(v.run!);
  const over = $derived(!!run.finished);
  const failed = $derived(run.steps.filter((s) => s.state === 'failed').length);
  const done = $derived(run.steps.filter((s) => s.state === 'done').length);
  // Only apps left: the panel can be used meanwhile.
  const onlyApps = $derived(!over && run.steps.every((s) => s.kind === 'app' || s.state === 'done' || s.state === 'failed'));
  const ready = $derived(over || onlyApps);
  const title = $derived(over && failed ? 'Setup finished, with something left' : ready ? `${mode.server} is ready` : `Setting up ${mode.server}`);
  const lede = $derived(
    over
      ? failed ? `${done} of ${run.steps.length} steps worked. The rest can be tried again.` : 'Everything is in place, and written down in Activity.'
      : onlyApps ? 'Your apps are still installing. You can start using the panel.' : 'You can close this page: it carries on by itself.');
  const backup = $derived(v.server?.backups && v.server.backup ? nextBackup(v.server.backup) : '');
  const WORD = { waiting: 'Waiting', running: 'Working…', done: 'Done', failed: 'Failed' };
</script>

<Head {title} {lede} />

{#if wizard.away}
  <Note title="The panel is starting again"><span>Switching pages on or off restarts it. This page goes on by itself in a moment.</span></Note>
{/if}

{#if run.steps.length}
  <Card>
    <ul class="c-list" aria-live="polite">
      {#each run.steps as s (s.label)}
        <li>
          <span class="i {s.state}" aria-hidden="true">
            {#if s.state === 'done'}<CircleCheck size={17} />{:else if s.state === 'failed'}<CircleX size={17} />{:else if s.state === 'running'}<Loader size={17} />{:else}<Clock size={17} />{/if}
          </span>
          <div class="c-item"><span class="lab">{s.label}</span>{#if s.error}<span class="c-bad">{s.error}</span>{/if}</div>
          <span class="muted c-small">{s.state === 'running' && s.detail ? s.detail : WORD[s.state]}</span>
        </li>
      {/each}
    </ul>
    {#if over && failed}<div><Button onclick={() => void retrySetup()}>Try the failed {failed === 1 ? 'step' : 'steps'} again</Button></div>{/if}
  </Card>
{/if}

{#if ready}
  <Invites />
  <div class="c-tight">
    <span class="c-eyebrow">Good next steps</span>
    <div class="c-grid" style="--min: 320px">
      <button class="next" onclick={() => openPanel('home')}><IconTile size={38}><House /></IconTile><span class="c-item"><span>Go to Home</span><span>See {mode.server} at a glance</span></span><ChevronRight size={16} /></button>
      {#if v.pages.on.includes('git')}
        <button class="next" onclick={() => openPanel('git')}><IconTile size={38}><GitBranch /></IconTile><span class="c-item"><span>Bring in a repository from GitHub</span><span>Git hosting is on</span></span><ChevronRight size={16} /></button>
      {/if}
      {#if backup}
        <button class="next" onclick={() => openPanel('backups')}><IconTile size={38}><Archive /></IconTile><span class="c-item"><span>Run a first backup</span><span>Rather than wait for {backup}</span></span><ChevronRight size={16} /></button>
      {/if}
    </div>
  </div>
  <div class="c-row">
    <Button size="lg" variant="primary" onclick={() => openPanel()}>Open CirrusUX</Button>
    <span class="faint c-small">You can run setup again from Settings.</span>
  </div>
{/if}

<style>
  .i { display: inline-flex; color: var(--text-faint); }
  .i.done { color: var(--ok); } .i.failed { color: var(--bad); } .i.running { color: var(--accent); }
  .i.running :global(svg) { animation: spin 1.4s linear infinite; }
  .c-item > .lab { font-weight: 500; }
  @keyframes spin { to { transform: rotate(1turn); } }
  @media (prefers-reduced-motion: reduce) { .i.running :global(svg) { animation: none; } }
  .next { display: flex; gap: 14px; align-items: center; padding: 14px 16px; border-radius: var(--radius); background: var(--surface); border: 1px solid var(--border); text-align: left; min-width: 0; }
  .next:hover { border-color: var(--border-strong); }
  .next > :global(svg) { flex: none; color: var(--text-faint); }
  .next .c-item { flex-basis: 0; }
</style>
