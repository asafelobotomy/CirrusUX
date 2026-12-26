<script lang="ts">
  // The settings people change most, in a drawer over the list. Each saved
  // change is its own confirmed, logged and undoable step.
  import Button from '../components/Button.svelte';
  import Drawer from '../components/Drawer.svelte';
  import IconTile from '../components/IconTile.svelte';
  import CodeText from './CodeText.svelte';
  import { getBuildSettings, getMirror, getRepo, listSecrets, type Repo } from './api';
  import { pushMode, scheduleMode, settingsArgs, type BuildSettings, type PushMode, type SecretInfo } from './builds';
  import { ruleWords, type MirrorView } from './mirror';
  import { confirmGit } from './actions';
  import { gitHref } from './diff';
  import { reload } from './state.svelte';
  import { has, mode, sleeps } from '../api.svelte';
  import { fmtDay } from '../time.svelte';
  import { GitBranch, Lock, Plus } from '../icons';

  let { name = $bindable() }: { name: string | null } = $props();
  let open = $state(false);
  let repo = $state<Repo | null>(null);
  let build = $state<BuildSettings | null>(null);
  let secrets = $state<SecretInfo[]>([]);
  let mirror = $state<MirrorView | null>(null);
  let error = $state('');
  let description = $state('');
  let push = $state<PushMode>('off');
  let protect = $state('default');

  $effect(() => {
    open = name !== null;
    if (!name) return;
    const want = name;
    repo = null; build = null; mirror = null; secrets = []; error = '';
    getRepo(want).then((r) => { if (want === name) { repo = r; description = r.description; protect = r.protect ?? 'default'; } }, (e: Error) => (error = e.message));
    if (has('builds') || !mode.live) {
      getBuildSettings(want).then((s) => { if (want === name) { build = s; push = pushMode(s); } }, () => {});
      listSecrets(want).then((s) => { if (want === name) secrets = s; }, () => {});
    }
    getMirror(want).then((m) => { if (want === name) mirror = m; }, () => {});
  });
  $effect(() => {
    if (!open) name = null;
  });

  const full = $derived(name ? gitHref({ repo: name, tab: 'settings' }) : '#/git');
  const changes = $derived.by(() => {
    if (!repo) return [];
    const out: { action: string; args: Record<string, string> }[] = [];
    if (description !== repo.description) out.push({ action: 'git_describe', args: { name: repo.name, description } });
    if (build && push !== pushMode(build)) out.push({ action: 'git_build_settings', args: { name: repo.name, ...settingsArgs(push, scheduleMode(build), build.tagFrom ?? '') } });
    if (protect !== (repo.protect ?? 'default')) out.push({ action: 'git_protect', args: { name: repo.name, mode: protect, ...(repo.protectTags ? { tags: repo.protectTags } : {}) } });
    return out;
  });
  const PUSH = $derived<{ v: PushMode; l: string }[]>([
    { v: 'off', l: 'Only when I press Run a build' },
    { v: 'wait', l: sleeps() ? 'Once the server is awake' : 'On every push' },
    ...(sleeps() ? [{ v: 'wake' as PushMode, l: 'Wake the server for it' }] : []),
  ]);

  // One confirmation after another: the next opens when the last has worked.
  function save(): void {
    const queue = [...changes];
    open = false;
    const step = (): void => {
      const next = queue.shift();
      if (next) confirmGit(next, () => { reload(); step(); });
    };
    step();
  }
</script>

<Drawer bind:open title={name ?? ''} subtitle="Settings">
  {#snippet icon()}<IconTile><GitBranch size={17} /></IconTile>{/snippet}
  {#if error}
    <p class="c-warn"><CodeText text={error} /></p>
  {:else if !repo}
    <p class="muted">Loading…</p>
  {:else}
    <section><label class="c-field"><strong>Description</strong><input class="c-input" bind:value={description} maxlength="200" /></label></section>
    {#if build}
      <section>
        <fieldset>
          <legend>Build when someone pushes</legend>
          <p class="muted c-small">Builds started by a push never get secrets.</p>
          {#each PUSH as o (o.v)}<label class="radio"><input type="radio" bind:group={push} value={o.v} />{o.l}</label>{/each}
        </fieldset>
      </section>
    {/if}
    <section>
      <label class="c-field"><strong>Protected branches</strong>
        <span class="muted">What a forced push may not replace.</span>
        <select class="c-input" bind:value={protect}>
          <option value="default">{repo.defaultBranch || 'The default branch'} can't be rewritten</option>
          <option value="all">No branch can be rewritten</option>
          <option value="off">Any branch can be rewritten</option>
        </select>
      </label>
    </section>
    {#if mirror}
      <section>
        <h3>Copy to GitHub</h3>
        <p class="muted c-small c-wrap">{mirror.repo?.url ? `${mirror.repo.url}, ${ruleWords(mirror.repo.mode || mirror.default.mode, mirror.repo.hours || mirror.default.hours || 6)}.` : 'Not set up for this repository.'}</p>
        <a class="c-link" href={full}>{mirror.repo?.url ? 'Change it' : 'Set it up'}</a>
      </section>
    {/if}
    {#if build}
      <section>
        <h3>Build secrets</h3>
        <p class="muted c-small">{#if secrets.length}{#each secrets as s, i (s.name)}{i ? ', ' : ''}<Lock size={12} /> <code>{s.name}</code>, set {fmtDay(new Date(s.updated))}{/each}{:else}None yet.{/if}</p>
        <a class="c-link add" href={full}><Plus size={14} />Add a secret</a>
      </section>
    {/if}
  {/if}
  {#snippet footer()}
    <a class="c-link" href={full}>All settings for {name}</a>
    <div class="c-row"><Button onclick={() => (open = false)}>Cancel</Button><Button variant="primary" disabled={!changes.length} onclick={save}>Save…</Button></div>
  {/snippet}
</Drawer>

<style>
  section { padding: 18px 0; border-bottom: 1px solid var(--border); display: flex; flex-direction: column; align-items: flex-start; gap: 8px; }
  section:last-child { border-bottom: 0; }
  .c-field { width: 100%; } .c-field strong, h3, legend { color: var(--text); font-size: 0.934rem; font-weight: 600; }
  fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  .radio { display: flex; align-items: center; gap: 10px; cursor: pointer; }
  .radio input { width: 18px; height: 18px; accent-color: var(--accent); }
  .add { display: inline-flex; align-items: center; gap: 6px; }
</style>
