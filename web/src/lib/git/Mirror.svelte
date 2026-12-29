<script lang="ts">
  // Copies to GitHub or another Git server: this repository's address,
  // rule and own token, then the server's own rule and GitHub token.
  // Tokens are typed once and never shown.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { fmtAgo, fmtDay } from '../time.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { copyToGitHub, pullFromGitHub, deleteMirrorToken, deleteOwnToken, getMirror, putMirrorToken, putOwnToken, type Repo } from './api';
  import { confirmGit } from './actions';
  import { gitData, reload } from './state.svelte';
  import { MODES, isGitHub, place, ruleArgs, ruleWords, validHours, validRemoteURL, pullArg, PULLS, type MirrorView } from './mirror';

  let { repo, all }: { repo: Repo; /** The rule and token every repository shares, which need more than this one. */ all: boolean } = $props();
  let view = $state<MirrorView | null>(null);
  let url = $state('');
  let rule = $state('');
  let hours = $state(6);
  let defMode = $state('off');
  let defHours = $state(6);
  let token = $state('');
  let pull = $state('');
  let report = $state(false);
  let ownUser = $state('');
  let ownToken = $state('');
  let busy = $state(false);

  function show(v: MirrorView) {
    view = v;
    url = v.repo?.url ?? '';
    rule = v.repo?.mode ?? '';
    hours = v.repo?.hours || 6;
    pull = pullArg(v.repo);
    report = !!v.repo?.report;
    ownUser = v.user ?? '';
    defMode = v.default.mode || 'off';
    defHours = v.default.hours || 6;
  }
  $effect(() => {
    void gitData.v;
    getMirror(repo.name).then(show, () => {});
  });

  // A number of hours set from the command line stays on the list.
  const pulls = $derived(PULLS.some((p) => p.value === pullArg(view?.repo)) ? PULLS : [...PULLS, { value: pullArg(view?.repo), label: `Every ${view?.repo?.pullMinutes ? `${view.repo.pullMinutes} minutes` : `${view?.repo?.pull} hours`}` }]);
  const repoOK = $derived(url === '' || (validRemoteURL(url) && (rule !== 'timer' || validHours(hours))));
  const saved = $derived(view?.repo?.url ?? '');
  const where = $derived(saved ? place(saved) : 'GitHub');
  const repoChanged = $derived(!!view && (url !== (view.repo?.url ?? '') || rule !== (view.repo?.mode ?? '') || (rule === 'timer' && hours !== view.repo?.hours) || pull !== pullArg(view.repo) || (report && isGitHub(url)) !== !!view.repo?.report));
  const defChanged = $derived(!!view && (defMode !== (view.default.mode || 'off') || (defMode === 'timer' && defHours !== view.default.hours)));

  function saveToken() {
    const v = token.trim();
    ask({
      title: `${view?.tokenSet ? 'Replace' : 'Set'} the GitHub token?`,
      body: 'Used only to copy repositories to GitHub. It needs write access to the contents of those repositories, and no more. Never shown again.',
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

  function saveOwn() {
    const v = ownToken.trim();
    const user = ownUser.trim();
    ask({
      title: `${view?.ownSet ? 'Replace' : 'Set'} the token for ${where}?`,
      body: `The gateway signs in to ${where} with it for ${repo.name} alone, and sends it to no other host. Give it write access to that one repository. It is kept on the gateway and never shown again.`,
      command: `set_copy_token repo=${repo.name} value=(hidden)`,
      confirmLabel: view?.ownSet ? 'Replace' : 'Save',
      changelog: `${view?.ownSet ? 'Replaced the' : 'Set a'} token for ${repo.name} at ${where}`,
      undo: 'Delete it, or set the old one again',
      run: () => {
        if (!mode.live) return toast('Token saved (demo: nothing changed)', 'info');
        putOwnToken(repo.name, user, v).then(() => { ownToken = ''; toast('Token saved', 'ok'); reload(); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }

  function dropOwn() {
    ask({
      title: `Delete the token for ${where}?`,
      body: isGitHub(saved) ? `${repo.name} goes back to the GitHub token set for every repository.` : `Copies of ${repo.name} to ${where} stop until a token is set again.`,
      command: `delete_copy_token repo=${repo.name}`,
      confirmLabel: 'Delete',
      danger: true,
      changelog: `Deleted the token of ${repo.name} for copies`,
      run: () => {
        if (!mode.live) return toast('Token deleted (demo: nothing changed)', 'info');
        deleteOwnToken(repo.name).then(() => { toast('Token deleted', 'ok'); reload(); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }

  function bringIn() {
    ask({
      title: `Bring ${repo.name} in from ${where}?`,
      body: `Fetches ${view?.repo?.url} once. New commits, branches and tags are added. Nothing here is overwritten or deleted: where the two differ, this server's stays.`,
      command: `bring_in_from_github repo=${repo.name}`,
      confirmLabel: 'Bring in',
      changelog: `Brought in what ${where} has of ${repo.name} and this server lacks`,
      run: () => {
        if (!mode.live) return toast('Brought in (demo: nothing changed)', 'info');
        busy = true;
        pullFromGitHub(repo.name).then((r) => toast(r.done, 'ok'), (e) => toast(String(e?.message ?? e), 'warn')).finally(() => { busy = false; reload(); });
      },
    });
  }

  function copyNow() {
    ask({
      title: `Copy ${repo.name} to ${where} now?`,
      body: `Pushes what's missing to ${view?.repo?.url}, even if builds failed. Nothing there is overwritten or deleted.`,
      command: `copy_to_github repo=${repo.name}`,
      confirmLabel: 'Copy now',
      changelog: `Asked for a copy of ${repo.name} now`,
      run: () => {
        if (!mode.live) return toast('Copied (demo: nothing changed)', 'info');
        busy = true;
        copyToGitHub(repo.name).then((r) => toast(r.done, 'ok'), (e) => toast(String(e?.message ?? e), 'warn')).finally(() => { busy = false; reload(); });
      },
    });
  }
</script>

<Card title="Copy elsewhere" subtitle="To GitHub or another Git server. Never overwrites or deletes anything there.">
  <form class="c-stack" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_mirror', args: { name: repo.name, url, ...ruleArgs(url ? rule : '', hours), pull: url ? pull : '', report: report && isGitHub(url) ? 'yes' : 'no' } }, reload); }}>
    <label class="c-field">Address<input class="c-input mono" bind:value={url} placeholder="https://github.com/owner/repository" spellcheck="false" autocomplete="off" disabled={!all} /></label>
    {#if url && !validRemoteURL(url)}<p class="c-warn c-small">Use https://host/owner/repository, with no name or password in it.</p>{/if}
    {#if saved && url && validRemoteURL(url) && place(url) !== place(saved) && view?.ownSet}<p class="c-warn c-small">Saving this deletes the token set for {where}, which is another host.</p>{/if}
    <fieldset class="opts" disabled={!all || !url}>
      <legend class="sr-only">When to copy</legend>
      <label><input type="radio" bind:group={rule} value="" />Default: {ruleWords(view?.default.mode || 'off', view?.default.hours ?? 0)}</label>
      {#each MODES as m (m.value)}<label><input type="radio" bind:group={rule} value={m.value} />{m.label}</label>{/each}
    </fieldset>
    {#if rule === 'timer' && url}<label class="c-field hours">Hours between copies<input class="c-input" type="number" min="1" max="720" bind:value={hours} /></label>{/if}
    {#if url}<label class="c-field hours">Bring in new commits<select class="c-input" bind:value={pull} disabled={!all}>{#each pulls as p (p.value)}<option value={p.value}>{p.label}</option>{/each}</select></label>{/if}
    {#if url && isGitHub(url)}<div class="opts"><label><input type="checkbox" bind:checked={report} disabled={!all} /><span>Show build results on GitHub<br /><span class="muted c-small">The token needs write access to commit statuses.</span></span></label></div>{/if}
    {#if all}<div class="c-row">
      <Button type="submit" variant="primary" disabled={!repoChanged || !repoOK}>Save…</Button>
      {#if saved}<Button type="button" onclick={copyNow} disabled={busy || !view?.canCopy}>Copy now…</Button><Button type="button" variant="ghost" onclick={bringIn} disabled={busy}>Bring in…</Button>{/if}
    </div>{/if}
  </form>
  {#if all && saved}
    <form class="c-row own" onsubmit={(e) => { e.preventDefault(); if (ownToken.trim().length >= 8) saveOwn(); }}>
      <label class="c-field">Sign-in name<input class="c-input mono" bind:value={ownUser} placeholder="Often not needed" maxlength="100" spellcheck="false" autocomplete="off" /></label>
      <label class="c-field grow">Token for {where}{view?.ownSet ? `, set ${fmtDay(new Date(view.ownSet))}` : ''}<input class="c-input mono" type="password" bind:value={ownToken} placeholder={view?.ownSet ? 'A new one, to replace it' : isGitHub(saved) ? 'Only if this repository needs its own' : ''} autocomplete="off" /></label>
      <Button type="submit" disabled={ownToken.trim().length < 8}>Save…</Button>{#if view?.ownSet}<Button type="button" variant="danger" onclick={dropOwn}>Delete…</Button>{/if}
    </form>
  {/if}
  {#if saved && !view?.canCopy}<p class="c-warn c-small">To start copying, add a token for {where}.</p>{/if}
  {#if view?.pullError}<p class="c-warn c-small">The last timed bring-in failed: <CodeText text={view.pullError} /></p>
  {:else if view?.lastPull && view.repo?.pull}<p class="muted c-small">Last checked for new commits {fmtAgo(new Date(view.lastPull))}.</p>{/if}
  {#if view?.reportError}<p class="c-warn c-small">Build results aren't shown on GitHub: <CodeText text={view.reportError} /></p>{/if}
  {#if view?.error}<p class="c-warn c-small">The last copy failed: <CodeText text={view.error} /></p>
  {:else if view?.lastCopy}<p class="muted c-small">Last copied {fmtAgo(new Date(view.lastCopy))}.</p>{/if}
</Card>

{#if all}
  <Card title="Copies to GitHub" subtitle="The default for every repository with an address, and the GitHub token.">
    <div class="c-grid" style="--min: 300px">
      <form class="c-tight" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_mirror_default', args: ruleArgs(defMode, defHours) }, reload); }}>
        <label class="c-field">When to copy<select class="c-input" bind:value={defMode}>{#each MODES as m (m.value)}<option value={m.value}>{m.label}</option>{/each}</select></label>
        {#if defMode === 'timer'}<label class="c-field hours">Hours between copies<input class="c-input" type="number" min="1" max="720" bind:value={defHours} /></label>{/if}
        <div><Button type="submit" disabled={!defChanged || (defMode === 'timer' && !validHours(defHours))}>Save…</Button></div>
      </form>
      <form class="c-tight" onsubmit={(e) => { e.preventDefault(); if (token.trim().length >= 20) saveToken(); }}>
        <label class="c-field">GitHub token{view?.tokenSet ? `, set ${fmtDay(new Date(view.tokenSet))}` : ''}<input class="c-input mono" type="password" bind:value={token} placeholder={view?.tokenSet ? 'New token' : ''} autocomplete="off" /></label>
        <div class="c-row"><Button type="submit" disabled={token.trim().length < 20}>Save…</Button>{#if view?.tokenSet}<Button type="button" variant="danger" onclick={dropToken}>Delete…</Button>{/if}</div>
      </form>
    </div>
  </Card>
{/if}

<style>
  .hours { max-width: 220px; }
  .own { align-items: flex-end; margin-top: 14px; }
  .own .grow { flex: 1; min-width: 200px; }
  select { width: 100%; }
</style>
