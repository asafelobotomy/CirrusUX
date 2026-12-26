<script lang="ts">
  // Copies to GitHub: this repository's address and rule, then the
  // server's own rule and the token, which is typed once and never shown.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { copyToGitHub, pullFromGitHub, deleteMirrorToken, getMirror, putMirrorToken, type Repo } from './api';
  import { confirmGit } from './actions';
  import { gitData, reload } from './state.svelte';
  import { MODES, ruleArgs, ruleWords, validGitHubURL, validHours, type MirrorView } from './mirror';

  let { repo }: { repo: Repo } = $props();
  let view = $state<MirrorView | null>(null);
  let url = $state('');
  let rule = $state('');
  let hours = $state(6);
  let defMode = $state('off');
  let defHours = $state(6);
  let token = $state('');
  let busy = $state(false);

  function show(v: MirrorView) {
    view = v;
    url = v.repo?.url ?? '';
    rule = v.repo?.mode ?? '';
    hours = v.repo?.hours || 6;
    defMode = v.default.mode || 'off';
    defHours = v.default.hours || 6;
  }
  $effect(() => {
    void gitData.v;
    getMirror(repo.name).then(show, () => {});
  });

  const repoOK = $derived(url === '' || (validGitHubURL(url) && (rule !== 'timer' || validHours(hours))));
  const repoChanged = $derived(!!view && (url !== (view.repo?.url ?? '') || rule !== (view.repo?.mode ?? '') || (rule === 'timer' && hours !== view.repo?.hours)));
  const defChanged = $derived(!!view && (defMode !== (view.default.mode || 'off') || (defMode === 'timer' && defHours !== view.default.hours)));

  function saveToken() {
    const v = token.trim();
    ask({
      title: `${view?.tokenSet ? 'Replace' : 'Set'} the GitHub token?`,
      body: 'The gateway signs in to GitHub with it to copy repositories there, and sends it nowhere else. Give it write access to the contents of only the repositories you copy. It is kept on the gateway and never shown again.',
      command: 'set_github_token value=(hidden)',
      confirmLabel: view?.tokenSet ? 'Replace' : 'Save',
      changelog: `${view?.tokenSet ? 'Replaced' : 'Set'} the GitHub token for copies`,
      undo: 'Delete it, or set the old one again',
      run: () => {
        if (!mode.live) return toast('Token saved (demo: nothing changed)', 'info');
        putMirrorToken(v).then(() => { token = ''; toast('Token saved', 'ok'); reload(); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }

  function dropToken() {
    ask({
      title: 'Delete the GitHub token?',
      body: 'Copies to GitHub stop until a token is set again.',
      command: 'delete_github_token',
      confirmLabel: 'Delete',
      danger: true,
      changelog: 'Deleted the GitHub token for copies',
      run: () => {
        if (!mode.live) return toast('Token deleted (demo: nothing changed)', 'info');
        deleteMirrorToken().then(() => { toast('Token deleted', 'ok'); reload(); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }

  function bringIn() {
    ask({
      title: `Bring ${repo.name} in from GitHub?`,
      body: `The gateway fetches ${view?.repo?.url} once, now. Branches GitHub has moved ahead are moved forward here, and branches and tags only GitHub has are added. Nothing here is overwritten or deleted: where the two differ, this server's stays and you are told.`,
      command: `bring_in_from_github repo=${repo.name}`,
      confirmLabel: 'Bring in',
      changelog: `Brought in what GitHub has of ${repo.name} and this server lacks`,
      run: () => {
        if (!mode.live) return toast('Brought in (demo: nothing changed)', 'info');
        busy = true;
        pullFromGitHub(repo.name).then((r) => toast(r.done, 'ok'), (e) => toast(String(e?.message ?? e), 'warn')).finally(() => { busy = false; reload(); });
      },
    });
  }

  function copyNow() {
    ask({
      title: `Copy ${repo.name} to GitHub now?`,
      body: `Everything GitHub doesn't have yet is pushed to ${view?.repo?.url}, whatever the builds say. Nothing there is overwritten or deleted.`,
      command: `copy_to_github repo=${repo.name}`,
      confirmLabel: 'Copy now',
      changelog: `Asked for a copy of ${repo.name} to GitHub now`,
      run: () => {
        if (!mode.live) return toast('Copied (demo: nothing changed)', 'info');
        busy = true;
        copyToGitHub(repo.name).then((r) => toast(r.done, 'ok'), (e) => toast(String(e?.message ?? e), 'warn')).finally(() => { busy = false; reload(); });
      },
    });
  }
</script>

<Card title="Copy to GitHub" subtitle="Off unless you set it. The gateway pushes this repository to its GitHub address, and never overwrites or deletes anything there.">
  <form class="stack" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_mirror', args: { name: repo.name, url, ...ruleArgs(url ? rule : '', hours) } }, reload); }}>
    <input type="text" bind:value={url} placeholder="https://github.com/owner/repository" aria-label="GitHub address" spellcheck="false" autocomplete="off" />
    <div class="gx-row">
      <select bind:value={rule} aria-label="When to copy" disabled={!url}>
        <option value="">As the server's setting says ({ruleWords(view?.default.mode || 'off', view?.default.hours ?? 0)})</option>
        {#each MODES as m (m.value)}<option value={m.value}>{m.label}</option>{/each}
      </select>
      {#if rule === 'timer'}
        <label class="gx-row">every <input class="hours" type="number" min="1" max="720" bind:value={hours} aria-label="Hours between copies" /> hours</label>
      {/if}
      <Button size="sm" type="submit" disabled={!repoChanged || !repoOK}>Save…</Button>
      {#if view?.repo?.url}<Button size="sm" onclick={copyNow} disabled={busy || !view.tokenSet}>Copy now…</Button><Button size="sm" onclick={bringIn} disabled={busy}>Bring in from GitHub…</Button>{/if}
    </div>
  </form>
  {#if url && !validGitHubURL(url)}<p class="gx-warn gx-small">Write it as https://github.com/owner/repository.</p>{/if}
  {#if view?.repo?.url && !view.tokenSet}<p class="gx-warn gx-small">No GitHub token is set, so nothing is copied yet.</p>{/if}
  {#if view?.error}<p class="gx-warn gx-small">The last copy failed: <CodeText text={view.error} /></p>
  {:else if view?.lastCopy}<p class="muted gx-small">Last copied {new Date(view.lastCopy).toLocaleString()}.</p>{/if}
</Card>

<Card title="Copies to GitHub, for every repository" subtitle="The rule for repositories that have a GitHub address and no rule of their own, and the token the gateway signs in with.">
  <form class="gx-row" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_mirror_default', args: ruleArgs(defMode, defHours) }, reload); }}>
    <select bind:value={defMode} aria-label="When to copy, for every repository">
      {#each MODES as m (m.value)}<option value={m.value}>{m.label}</option>{/each}
    </select>
    {#if defMode === 'timer'}
      <label class="gx-row">every <input class="hours" type="number" min="1" max="720" bind:value={defHours} aria-label="Hours between copies" /> hours</label>
    {/if}
    <Button size="sm" type="submit" disabled={!defChanged || (defMode === 'timer' && !validHours(defHours))}>Save…</Button>
  </form>
  <form class="gx-row" onsubmit={(e) => { e.preventDefault(); if (token.trim().length >= 20) saveToken(); }}>
    <input type="password" bind:value={token} placeholder={view?.tokenSet ? 'A new token, to replace the one set' : 'GitHub token'} aria-label="GitHub token" autocomplete="off" />
    <Button size="sm" type="submit" disabled={token.trim().length < 20}>Save…</Button>
    {#if view?.tokenSet}<span class="muted">set {new Date(view.tokenSet).toLocaleDateString()}</span><Button size="sm" onclick={dropToken}>Delete…</Button>{/if}
  </form>
</Card>

<style>
  .stack { display: flex; flex-direction: column; gap: var(--space-2); }
  form input[type='text'], form input[type='password'] { flex: 1; min-width: 160px; max-width: 420px; }
  .hours { width: 5rem; }
  form + form { margin-top: var(--space-2); }
</style>
