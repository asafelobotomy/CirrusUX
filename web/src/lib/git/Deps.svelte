<script lang="ts">
  // The dependency check: asks osv.dev what is known against the versions
  // in the repository's lock files (docs/GIT.md "Dependency check").
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeText from './CodeText.svelte';
  import { checkDeps, getDeps, type DepsResult } from './api';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo } from '../time.svelte';

  let { repo, mayChange }: { repo: string; mayChange: boolean } = $props();
  let last = $state<DepsResult | null>(null);
  let busy = $state(false);
  let error = $state('');
  $effect(() => { getDeps(repo).then((r) => (last = r), () => {}); });

  function check() {
    ask({
      title: `Check the dependencies of ${repo}?`,
      body: `The names and versions of the packages in its lock files are sent to osv.dev, a public database of known vulnerabilities run by Google. No code, and not the repository's name. Nothing in the repository changes.`,
      command: `check_dependencies repo=${repo}`,
      confirmLabel: 'Check',
      changelog: `Checked the dependencies of ${repo} with osv.dev`,
      run: () => {
        if (!mode.live) return toast('Demo: nothing was sent', 'info');
        busy = true;
        error = '';
        checkDeps(repo).then((r) => { last = r; toast(r.found.length ? 'Something is known against a dependency' : 'Nothing known against the dependencies', r.found.length ? 'warn' : 'ok'); }, (e: Error) => (error = e.message)).finally(() => (busy = false));
      },
    });
  }
</script>

<Card title="Dependency check" subtitle="Looks up the packages this repository depends on for known vulnerabilities." info="Reads go.mod, package-lock.json, requirements.txt and Cargo.lock at the top of the default branch. It runs only when you press Check: nothing is sent by the clock. A clean result means nothing is known today, not that nothing is wrong.">
  {#if last}
    <p class:c-ok={last.found.length === 0} class:c-warn={last.found.length > 0}>
      {#if last.found.length === 0}Nothing is known against the {last.packages} {last.packages === 1 ? 'package' : 'packages'} checked.
      {:else}Something is known against {last.found.length} of {last.packages} {last.packages === 1 ? 'package' : 'packages'}.{/if}
    </p>
    {#if last.found.length}
      <ul>
        {#each last.found as f (f.ecosystem + f.name + f.version)}
          <li><span><code>{f.name}</code> {f.version} <span class="muted c-small">{f.ecosystem}</span></span>
            <span class="ids">{#each f.ids as id (id)}<a class="c-link c-small" href="https://osv.dev/vulnerability/{encodeURIComponent(id)}" target="_blank" rel="noopener noreferrer">{id}</a>{/each}</span></li>
        {/each}
      </ul>
    {/if}
    <p class="muted c-small">Checked {fmtAgo(new Date(last.at))} at commit <code>{last.commit.slice(0, 8)}</code>, from {last.files.join(', ')}.{#if last.left} {last.left} more packages weren't asked about: only the first 5,000 are.{/if}</p>
  {:else}
    <p class="muted">Not checked yet.</p>
  {/if}
  {#if error}<p class="c-warn"><CodeText text={error} /></p>{/if}
  {#if mayChange}<div><Button onclick={check} disabled={busy}>{busy ? 'Checking…' : 'Check…'}</Button></div>{/if}
</Card>

<style>
  ul { list-style: none; margin: 0 0 12px; padding: 0; }
  li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 6px 16px; padding: 8px 0; border-top: 1px solid var(--line); }
  .ids { display: flex; flex-wrap: wrap; gap: 4px 12px; }
  p { margin: 0 0 12px; }
</style>
