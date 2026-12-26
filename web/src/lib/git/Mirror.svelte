<script lang="ts">
  // Copies to GitHub: this repository's address and rule, then the
  // server's own rule and the token, which is typed once and never shown.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { fmtAgo, fmtDay } from '../time.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { copyToGitHub, pullFromGitHub, deleteMirrorToken, getMirror, putMirrorToken, type Repo } from './api';
  import { confirmGit } from './actions';
  import { gitData, reload } from './state.svelte';
  import { MODES, ruleArgs, ruleWords, validGitHubURL, validHours, type MirrorView } from './mirror';

  let { repo, all }: { repo: Repo; /** The rule and token every repository shares, which need more than this one. */ all: boolean } = $props();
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
  <form class="c-stack" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_mirror', args: { name: repo.name, url, ...ruleArgs(url ? rule : '', hours) } }, reload); }}>
    <label class="c-field">GitHub address<input class="c-input mono" bind:value={url} placeholder="https://github.com/owner/repository" spellcheck="false" autocomplete="off" disabled={!all} /></label>
    {#if url && !validGitHubURL(url)}<p class="c-warn c-small">Write it as https://github.com/owner/repository.</p>{/if}
    <fieldset class="opts" disabled={!all || !url}>
      <legend class="sr-only">When to copy</legend>
      <label><input type="radio" bind:group={rule} value="" />As set for every repository: {ruleWords(view?.default.mode || 'off', view?.default.hours ?? 0)}</label>
      {#each MODES as m (m.value)}<label><input type="radio" bind:group={rule} value={m.value} />{m.label}</label>{/each}
    </fieldset>
    {#if rule === 'timer' && url}<label class="c-field hours">Hours between copies<input class="c-input" type="number" min="1" max="720" bind:value={hours} /></label>{/if}
    {#if all}<div class="c-row">
      <Button type="submit" variant="primary" disabled={!repoChanged || !repoOK}>Save…</Button>
      {#if view?.repo?.url}<Button onclick={copyNow} disabled={busy || !view.tokenSet}>Copy now…</Button><Button variant="ghost" onclick={bringIn} disabled={busy}>Bring in from GitHub…</Button>{/if}
    </div>{/if}
  </form>
  {#if view?.repo?.url && !view.tokenSet}<p class="c-warn c-small">No GitHub token is set, so nothing is copied yet.</p>{/if}
  {#if view?.error}<p class="c-warn c-small">The last copy failed: <CodeText text={view.error} /></p>
  {:else if view?.lastCopy}<p class="muted c-small">Last copied {fmtAgo(new Date(view.lastCopy))}.</p>{/if}
</Card>

{#if all}
  <Card title="Copies to GitHub, for every repository" subtitle="The rule for repositories with a GitHub address and no rule of their own, and the token the gateway signs in with.">
    <div class="c-grid" style="--min: 300px">
      <form class="c-tight" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_mirror_default', args: ruleArgs(defMode, defHours) }, reload); }}>
        <label class="c-field">When to copy<select class="c-input" bind:value={defMode}>{#each MODES as m (m.value)}<option value={m.value}>{m.label}</option>{/each}</select></label>
        {#if defMode === 'timer'}<label class="c-field hours">Hours between copies<input class="c-input" type="number" min="1" max="720" bind:value={defHours} /></label>{/if}
        <div><Button type="submit" disabled={!defChanged || (defMode === 'timer' && !validHours(defHours))}>Save…</Button></div>
      </form>
      <form class="c-tight" onsubmit={(e) => { e.preventDefault(); if (token.trim().length >= 20) saveToken(); }}>
        <label class="c-field">GitHub token{view?.tokenSet ? `, set ${fmtDay(new Date(view.tokenSet))}` : ''}<input class="c-input mono" type="password" bind:value={token} placeholder={view?.tokenSet ? 'A new one, to replace it' : ''} autocomplete="off" /></label>
        <div class="c-row"><Button type="submit" disabled={token.trim().length < 20}>Save…</Button>{#if view?.tokenSet}<Button variant="danger" onclick={dropToken}>Delete…</Button>{/if}</div>
      </form>
    </div>
  </Card>
{/if}

<style>
  .hours { max-width: 180px; }
  select { width: 100%; }
</style>
