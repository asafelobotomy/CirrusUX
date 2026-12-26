<script lang="ts">
  // Description, default branch, rename and delete. Each is confirmed,
  // logged and can be undone from Activity.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { type Repo } from './api';
  import { confirmGit } from './actions';
  import { validRepoName } from './diff';
  import { codeHref } from './codes';
  import { reload } from './state.svelte';
  import { go } from '../state/ui.svelte';
  import { getBuildSettings } from './api';
  import Secrets from './Secrets.svelte';
  import { pushMode, scheduleMode, settingsArgs, validTagFrom, type PushMode } from './builds';
  import Mirror from './Mirror.svelte';
  import Health from './Health.svelte';
  import { can, has, mode, sleeps } from '../api.svelte';
  import { gitData } from './state.svelte';
  import { Info } from '../icons';

  let { repo, mayChange }: { repo: Repo; mayChange: boolean } = $props();

  // Start from the repository's values; the fields are the person's to edit.
  let description = $state('');
  let branch = $state('');
  let newName = $state('');
  let protect = $state('default');
  let protectTags = $state('versions');
  $effect.pre(() => {
    protect = repo.protect ?? 'default';
    protectTags = repo.protectTags ?? 'versions';
    description = repo.description;
    branch = repo.defaultBranch;
    newName = repo.name;
  });

  // Builds on push, when the server can build (docs/BUILDS.md).
  let pushNow = $state<PushMode>('off');
  let push = $state<PushMode>('off');
  let schedNow = $state<PushMode>('off');
  let sched = $state<PushMode>('off');
  let requireNow = $state(false);
  let require = $state(false);
  let tagNow = $state('');
  let tagFrom = $state('');
  $effect(() => {
    void gitData.v;
    getBuildSettings(repo.name).then((s) => { pushNow = push = pushMode(s); schedNow = sched = scheduleMode(s); tagNow = tagFrom = s.tagFrom ?? ''; requireNow = require = !!s.require; }, () => {});
  });

  const dflt = $derived(repo.defaultBranch || 'The default branch');
  const wakes = $derived(sleeps());
  const when = $derived<{ v: PushMode; push: string; sched: string }[]>([
    { v: 'off', push: 'Only when I press Run a build', sched: 'Never' },
    { v: 'wait', push: wakes ? 'On every push, once the server is awake' : 'On every push', sched: wakes ? 'At the times the pipelines list, once the server is awake' : 'At the times the pipelines list' },
    ...(wakes ? [{ v: 'wake' as PushMode, push: 'On every push, waking the server if it sleeps', sched: 'At those times, waking the server if it sleeps' }] : []),
  ]);
  const saveBuilds = () => confirmGit({ action: 'git_build_settings', args: { name: repo.name, ...settingsArgs(push, sched, tagFrom) } }, reload);
  // Only this setting changes: the others go as they are saved.
  const saveRequire = () => confirmGit({ action: 'git_build_settings', args: { name: repo.name, ...settingsArgs(pushNow, schedNow, tagNow), require: require ? 'yes' : 'no' } }, reload);
  const saveProtect = (m: string, t: string) => confirmGit({ action: 'git_protect', args: { name: repo.name, mode: m, ...(repo.protectTags ? { tags: t } : {}) } }, reload);
  const builds = $derived(has('builds') || !mode.live);
</script>

<fieldset class="c-stack all" disabled={!mayChange}>
  <legend class="sr-only">Settings of {repo.name}</legend>
  {#if !mayChange}<p class="c-note"><Info />An owner can let you change repositories on the People page.</p>{/if}

  <Card title="Description and default branch" subtitle="The default branch is what new clones check out, and what the panel shows first.">
    <div class="c-grid" style="--min: 300px">
      <form class="c-tight" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_describe', args: { name: repo.name, description } }, reload); }}>
        <label class="c-field">Description<input class="c-input" bind:value={description} maxlength="200" /></label>
        <div><Button type="submit" disabled={description === repo.description}>Save…</Button></div>
      </form>
      <form class="c-tight" onsubmit={(e) => { e.preventDefault(); confirmGit({ action: 'git_default_branch', args: { name: repo.name, branch } }, reload); }}>
        <label class="c-field">Default branch<select class="c-input mono" bind:value={branch} disabled={!repo.branches.length}>{#each repo.branches as b (b.name)}<option value={b.name}>{b.name}</option>{:else}<option value={branch}>Push a branch first</option>{/each}</select></label>
        <div><Button type="submit" disabled={!repo.branches.length || branch === repo.defaultBranch}>Make it the default…</Button></div>
      </form>
    </div>
  </Card>

  {#if repo.protect || !mode.live}
    <Card title="Protected branches" subtitle="A protected branch can't have its history replaced by a forced push. The default branch can never be deleted by a push.">
      <form class="c-stack" onsubmit={(e) => { e.preventDefault(); saveProtect(protect, repo.protectTags ?? 'versions'); }}>
        <div class="opts">
          <label><input type="radio" bind:group={protect} value="default" /><span><code>{dflt}</code> can't be rewritten</span></label>
          <label><input type="radio" bind:group={protect} value="all" />No branch can be rewritten</label>
          <label><input type="radio" bind:group={protect} value="off" />Any branch can be rewritten</label>
        </div>
        <div><Button type="submit" variant="primary" disabled={protect === (repo.protect ?? 'default')}>Save…</Button></div>
      </form>
    </Card>
  {/if}

  {#if builds}
    <Card title="Builds by themselves" subtitle="Off unless you turn it on. These builds never get secrets, and waking the server is one choice for both.">
      <form class="c-stack" onsubmit={(e) => { e.preventDefault(); saveBuilds(); }}>
        <div class="c-grid" style="--min: 300px">
          <div class="opts" role="radiogroup" aria-label="When someone pushes"><h3 class="c-eyebrow">When someone pushes</h3>{#each when as w (w.v)}<label><input type="radio" bind:group={push} value={w.v} />{w.push}</label>{/each}</div>
          <div class="opts" role="radiogroup" aria-label="At set times"><h3 class="c-eyebrow">At set times</h3>{#each when as w (w.v)}<label><input type="radio" bind:group={sched} value={w.v} />{w.sched}</label>{/each}</div>
        </div>
        <p class="muted c-small">A push builds the branches its pipeline file names, or every branch if it names none.</p>
        <div><Button type="submit" variant="primary" disabled={push === pushNow && sched === schedNow}>Save…</Button></div>
      </form>
    </Card>
    <Card title="Tests before the default branch" subtitle="Work goes to another branch first, builds there, and reaches {dflt} once every build of that commit has passed.">
      <form class="c-stack" onsubmit={(e) => { e.preventDefault(); saveRequire(); }}>
        <div class="opts">
          <label><input type="radio" bind:group={require} value={false} /><span><code>{dflt}</code> takes any commit</span></label>
          <label><input type="radio" bind:group={require} value={true} /><span><code>{dflt}</code> only takes commits that passed their builds</span></label>
        </div>
        {#if require && pushNow === 'off'}<p class="c-note"><Info />Builds on push are off, so each commit has to be built by hand before it can go to {dflt}.</p>{/if}
        <div><Button type="submit" variant="primary" disabled={require === requireNow}>Save…</Button></div>
      </form>
    </Card>
    {#if mayChange}<Secrets {repo} />{/if}
  {/if}

  {#if builds || repo.protectTags}
    <Card title="Tags and releases" subtitle="A push that changes the version in a file on the default branch can tag a release. Protected tags can't be moved or deleted by a push; new ones can always be pushed.">
      <div class="c-grid" style="--min: 300px">
        {#if builds}
          <form class="c-tight" onsubmit={(e) => { e.preventDefault(); saveBuilds(); }}>
            <label class="c-field">Version file<input class="c-input mono" bind:value={tagFrom} maxlength="200" placeholder="VERSION, Cargo.toml or package.json" spellcheck="false" /><small>Leave it empty for no tags.</small></label>
            <div><Button type="submit" disabled={!validTagFrom(tagFrom) || tagFrom.trim() === tagNow}>Save…</Button></div>
          </form>
        {/if}
        {#if repo.protectTags || !mode.live}
          <form class="c-tight" onsubmit={(e) => { e.preventDefault(); saveProtect(repo.protect ?? 'default', protectTags); }}>
            <label class="c-field">Protected tags<select class="c-input" bind:value={protectTags}>
              <option value="versions">Version tags, such as v1.2 and 1.0.0</option>
              <option value="all">Every tag</option>
              <option value="off">None</option>
            </select><small>What a push may not move or delete.</small></label>
            <div><Button type="submit" disabled={protectTags === (repo.protectTags ?? 'versions')}>Save…</Button></div>
          </form>
        {/if}
      </div>
    </Card>
  {/if}

  <Mirror {repo} all={can('code', 'all')} />

  {#if mode.live}<Health {repo} {mayChange} />{/if}

  {#if mayChange}
    <Card title="Danger zone" tone="bad">
      <ul class="c-list">
        <li>
          <form class="c-row rename" onsubmit={(e) => {
            e.preventDefault();
            const to = newName;
            confirmGit({ action: 'git_rename', args: { name: repo.name, to } }, () => { go('git', encodeURIComponent(to) + '/settings'); reload(); });
          }}>
            <div class="c-item"><label for="new-name">Rename this repository</label><span>The old address stops working. Git answers it with <a href={codeHref('CG-301')}>CG-301</a>.</span>
              {#if newName && !validRepoName(newName)}<span class="c-warn">Lower-case letters, digits, dots, dashes and underscores; up to 64.</span>{/if}</div>
            <input id="new-name" class="c-input mono" bind:value={newName} spellcheck="false" autocomplete="off" />
            <Button type="submit" disabled={newName === repo.name || !validRepoName(newName)}>Rename…</Button>
          </form>
        </li>
        <li><div class="c-item"><span>Delete this repository</span><span>It moves to Deleted repositories and can be restored from there.</span></div>
          <Button variant="danger" onclick={() => confirmGit({ action: 'git_delete', args: { name: repo.name } }, () => { go('git'); reload(); })}>Delete…</Button></li>
      </ul>
    </Card>
  {/if}
</fieldset>

<style>
  .all { border: 0; margin: 0; padding: 0; min-width: 0; }
  .all :global(.opts) { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 11px; min-width: 0; }
  .all :global(.opts label) { display: flex; align-items: center; gap: 10px; cursor: pointer; }
  .all :global(input[type='radio']) { flex: none; width: 17px; height: 17px; margin: 0; accent-color: var(--accent); }
  .rename { flex: 1; } .rename .c-input { width: 220px; }
  select { width: 100%; }
</style>
