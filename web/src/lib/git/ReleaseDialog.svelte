<script lang="ts">
  // A new release, or a change to one: tag, title, notes and what it is.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { mode } from '../api.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import type { Repo } from './api';
  import { changeRelease, createRelease, writtenNotes, type Release, type ReleaseAsk } from './releases';
  import { isPrerelease, nextTag, validRefName } from './tagName';
  import { reload } from './state.svelte';

  let { open = $bindable(false), repo, old = null, github, tag: first = '' }: {
    open?: boolean; repo: Repo; /** The release to change; a new one if null. */ old?: Release | null;
    /** The repository is copied to GitHub, so a release can be too. */ github: boolean; /** The tag to start with. */ tag?: string;
  } = $props();
  let tag = $state('');
  let ref = $state('');
  let title = $state('');
  let notes = $state('');
  let draft = $state(false);
  let pre = $state(false);
  let there = $state(false);
  let writing = $state(false);
  $effect(() => {
    if (!open) return;
    tag = old?.tag ?? first;
    ref = repo.defaultBranch;
    title = old?.title ?? '';
    notes = old?.notes ?? '';
    draft = old?.draft ?? false;
    pre = old?.prerelease ?? isPrerelease(first);
    there = old?.github?.want ?? github;
  });
  const exists = $derived(repo.tags.some((t) => t.name === tag));
  const bad = $derived(tag !== '' && !validRefName(tag));
  const makesTag = $derived(!exists && !draft && (!old || old.draft));

  function write() {
    writing = true;
    writtenNotes(repo.name, tag, old?.target ?? ref.trim()).then((r) => (notes = r.notes), (e) => toast(String(e?.message ?? e), 'warn')).finally(() => (writing = false));
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    open = false;
    const a: ReleaseAsk = { title: title.trim(), draft, prerelease: pre, ...(github ? { github: there } : {}) };
    if (notes.trim() || old) a.notes = notes;
    if (!old) Object.assign(a, { tag, ...(exists ? {} : { target: ref.trim() }) });
    const publishes = !draft && (!old || old.draft);
    const what = !old ? (draft ? `Made a draft release of ${repo.name} ${tag}` : `Released ${repo.name} ${tag}`) : publishes ? `Released ${repo.name} ${tag}, which was a draft` : `Changed the release ${tag} of ${repo.name}`;
    ask({
      title: publishes ? `Release ${repo.name} ${tag}?` : old ? `Save the release ${tag}?` : `Save a draft of ${tag}?`,
      body: publishes
        ? 'Everyone who can read the repository here can see it and download its files.'
        : draft ? 'Only people who may change the repository see a draft. No tag is made until it is published.' : 'The change shows at once.',
      will: [
        ...(makesTag ? [`Make the tag ${tag}${old ? '' : ` at ${ref}`}, and start the builds that list it`] : []),
        ...(publishes && github && there ? ['Publish it on GitHub too, with its files'] : []),
      ],
      command: `${old ? 'change' : 'make'}_release repo=${repo.name} tag=${tag}`,
      confirmLabel: publishes ? 'Release it' : 'Save',
      changelog: what,
      ...(old ? {} : { undo: 'Delete the release. Its tag stays' }),
      run: () => {
        if (!mode.live) return toast(`${what} (demo: nothing changed)`, 'info');
        (old ? changeRelease(repo.name, old.id, a) : createRelease(repo.name, a)).then(() => { toast(what, 'ok'); reload(); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }
</script>

<Dialog bind:open wide label={old ? `Change ${old.tag}` : 'New release'}>
  <form class="c-stack" onsubmit={submit}>
    <h2>{old ? `Change ${old.tag}` : 'New release'}</h2>
    {#if !old}
      <div class="c-grid" style="--min: 220px">
        <label class="c-field">Tag<input class="c-input mono" bind:value={tag} oninput={() => (pre = isPrerelease(tag))} list="rel-tags" placeholder={nextTag(repo.tags.map((t) => t.name)) || 'v1.0.0'} autocomplete="off" spellcheck="false" />
          {#if bad}<span class="c-warn">Git doesn't allow that name.</span>{:else}<small>{exists ? 'This tag is there already.' : 'One that is there, or a new name.'}</small>{/if}</label>
        {#if !exists}<label class="c-field">Make the tag at<input class="c-input mono" bind:value={ref} list="rel-at" autocomplete="off" spellcheck="false" /><small>A branch or a commit's ID.</small></label>{/if}
      </div>
      <datalist id="rel-tags">{#each repo.tags as t (t.name)}<option value={t.name}></option>{/each}</datalist>
      <datalist id="rel-at">{#each repo.branches as b (b.name)}<option value={b.name}></option>{/each}</datalist>
    {/if}
    <label class="c-field">Title<input class="c-input" bind:value={title} maxlength="200" placeholder={tag} /></label>
    <label class="c-field">Notes<textarea class="c-input" rows="9" bind:value={notes} placeholder={old ? '' : 'Left empty, they are a list of the commits since the release before.'}></textarea></label>
    <div><Button size="sm" type="button" disabled={!tag || bad || writing} onclick={write}>Write them from the commits</Button></div>
    <fieldset class="opts">
      <legend class="sr-only">What it is</legend>
      <label><input type="checkbox" bind:checked={pre} />A pre-release, not for everyone yet</label>
      {#if !old || old.draft}<label><input type="checkbox" bind:checked={draft} />Keep it as a draft for now</label>{/if}
      {#if github}<label><input type="checkbox" bind:checked={there} />On GitHub too</label>{/if}
    </fieldset>
    <div class="end"><Button type="button" onclick={() => (open = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!tag || bad || (!old && !exists && !ref.trim())}>{draft ? 'Save the draft…' : old && !old.draft ? 'Save…' : 'Release it…'}</Button></div>
  </form>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  textarea { resize: vertical; }
  .opts { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  .opts label { display: flex; align-items: center; gap: 10px; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
