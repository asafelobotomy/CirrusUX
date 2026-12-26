<script lang="ts">
  // Push rules: what a push may bring. Checked on the server before
  // anything is kept (docs/GIT.md "Push rules").
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { confirmGit } from './actions';
  import { reload } from './state.svelte';
  import type { Repo } from './api';

  let { repo, mayChange }: { repo: Repo; mayChange: boolean } = $props();
  const now = $derived(repo.rules ?? { secrets: true, maxFileMB: 0, blocked: [] });
  let secrets = $state(true);
  let maxFile = $state(0);
  let blocked = $state('');
  $effect(() => { secrets = now.secrets; maxFile = now.maxFileMB; blocked = now.blocked.join(' '); });

  const names = $derived(blocked.split(/[\s,]+/).filter(Boolean));
  const ok = $derived(Number.isInteger(maxFile) && maxFile >= 0 && maxFile <= 4096 && names.length <= 20 && names.every((n) => /^[A-Za-z0-9._*?[\]-]{1,100}$/.test(n)));
  const changed = $derived(secrets !== now.secrets || maxFile !== now.maxFileMB || names.join(' ') !== now.blocked.join(' '));
  const save = () => confirmGit({ action: 'git_push_rules', args: { name: repo.name, secrets: secrets ? 'on' : 'off', max_file: String(maxFile), blocked: names.join(' ') } }, reload);
</script>

<Card title="Push rules" subtitle="A push that breaks one is refused whole." info="Checked on the server before anything is kept. Only what a push adds is looked at, not what is already here, and not imports or bring-ins.">
  <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (ok && changed) save(); }}>
    <label class="check"><input type="checkbox" bind:checked={secrets} disabled={!mayChange} />Refuse keys and tokens<span class="muted c-small">Private keys and access tokens of common services. To push one anyway: <code>git push -o allow-secrets</code></span></label>
    <div class="c-grid" style="--min: 240px">
      <label class="c-field">Largest file, in MiB<input class="c-input" type="number" min="0" max="4096" bind:value={maxFile} disabled={!mayChange} /><span class="muted c-small">0 is no limit.</span></label>
      <label class="c-field">Blocked file names<input class="c-input mono" bind:value={blocked} placeholder=".env *.pem" spellcheck="false" autocomplete="off" disabled={!mayChange} /><span class="muted c-small">Separated by spaces. * stands for any letters.</span></label>
    </div>
    {#if !ok}<p class="c-warn c-small">Use up to 20 names made of letters, digits, dots, dashes, * and ?.</p>{/if}
    {#if mayChange}<div><Button type="submit" disabled={!ok || !changed}>Save…</Button></div>{/if}
  </form>
</Card>

<style>
  .check { display: grid; grid-template-columns: auto 1fr; gap: 2px 10px; align-items: center; }
  .check span { grid-column: 2; }
</style>
