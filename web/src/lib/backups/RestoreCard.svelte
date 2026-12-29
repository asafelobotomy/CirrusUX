<script lang="ts">
  // Opening a backup with the owner's key: to check it, or to put one app's
  // files back. The key is typed here each time and kept nowhere.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import JobList from '../store/JobList.svelte';
  import { mode } from '../api.svelte';
  import { live, needsAgent } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { store } from '../state/store.svelte';
  import { fmtDayTime } from '../time.svelte';
  import { confirmOpen } from './actions';
  import { hasAgeKey } from './copy';

  const files = $derived(live.backups.filter((b) => b.encrypted).sort((a, b) => b.at.getTime() - a.at.getTime()));
  const why = $derived(needsAgent('backup_check') ?? (power.state === 'awake' ? undefined : `Wake ${mode.server} first`));
  const jobs = $derived(store.jobs.filter((j) => j.action === 'restore' || j.action === 'backup-check'));
  const busy = $derived(jobs.some((j) => j.state === 'running'));
  let file = $state('');
  let what = $state('');
  let key = $state('');
  const chosen = $derived(files.some((x) => x.file === file) ? file : (files[0]?.file ?? ''));
  const ready = $derived(hasAgeKey(key));
  // Said under the box: a disabled button alone doesn't say what is wrong.
  const keyProblem = $derived(!key.trim() || ready ? '' : /AGE-SECRET-KEY-/.test(key) ? "That isn't one whole age key. Paste the key, or its file, with nothing else." : /(^|\s)age1[a-z0-9]+/.test(key) ? 'That is the public key. The backup opens with the secret one, which starts with AGE-SECRET-KEY-1.' : "That isn't an age key. It starts with AGE-SECRET-KEY-1.");

  function go() {
    const app = store.installed.find((a) => a.id === what);
    // The key leaves the page as soon as it is sent.
    confirmOpen(chosen, key, app ? { id: app.id, name: app.name } : null, () => (key = ''));
  }
</script>

<Card title="Check or restore" subtitle="Check that a backup opens, or put one app's files back."
  info="A backup nobody has opened may not be one. Check one now and then, for example when you change your key.">
  {#if files.length}
    <form onsubmit={(e) => { e.preventDefault(); if (ready && !why && !busy) go(); }}>
      <div class="c-grid" style="--min: 240px">
        <label class="c-field">Backup<select class="c-input" value={chosen} onchange={(e) => (file = e.currentTarget.value)}>{#each files as x (x.file)}<option value={x.file}>{fmtDayTime(x.at)}</option>{/each}</select></label>
        <label class="c-field">What to do<select class="c-input" bind:value={what}><option value="">Check the backup</option>{#each store.installed as a (a.id)}<option value={a.id}>Restore {a.name}</option>{/each}</select></label>
      </div>
      <label class="c-field">Your backup key
        <input class="c-input mono" type="password" bind:value={key} placeholder="AGE-SECRET-KEY-…" autocomplete="off" spellcheck="false" /></label>
      {#if keyProblem}<p class="c-warn c-small" role="alert">{keyProblem}</p>{/if}
      <p class="muted c-small">It goes to {mode.server}{mode.setup === 'split' && mode.gateway !== mode.server ? ` through ${mode.gateway}` : ''} for this one time, stays in memory, and isn't saved. While it is there, someone who has taken over {mode.server} could read it.</p>
      <div><Button type="submit" disabled={!ready || !!why || busy} title={why ?? (busy ? 'One is running already' : ready ? undefined : 'Paste the key first')}>{what ? 'Restore…' : 'Check…'}</Button></div>
    </form>
  {:else}<p class="muted">There is no encrypted backup to open yet.</p>{/if}
  {#if jobs.length}<JobList actions={['restore', 'backup-check']} />{/if}
  <details>
    <summary>Restore other files, or after losing the server</summary>
    <p class="muted c-small">Run this on the machine that has your key.</p>
    <CodeLine text="age -d -i identity.txt {files[0]?.file ?? 'FILE.tar.zst.age'} | tar --zstd -xf - -C /restore/here" label="Copy command" wrap />
  </details>
</Card>

<style>
  form { display: flex; flex-direction: column; gap: 12px; }
  form p { margin: 0; }
  details p { margin: 8px 0; }
  summary { cursor: pointer; }
</style>
