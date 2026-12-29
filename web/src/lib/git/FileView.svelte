<script lang="ts">
  import { fmtBytes } from '../format';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Markdown from './Markdown.svelte';
  import { getBlame, putFile, rawUrl, type Blame, type Blob } from './api';
  import { reload } from './state.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { gitHref } from './diff';
  import { fmtAgo } from '../time.svelte';
  import { mode } from '../api.svelte';
  import { plural } from './people';
  import { Download, History, Pencil } from '../icons';

  let { repo, ref, blob, href, tip, needsBuilds = false }: { repo: string; ref: string; blob: Blob; href: (path: string) => string; /** The commit ref is at when it is a branch this person may change: the file can then be edited. */ tip?: string; /** The branch only takes commits that passed their builds, so an edit here would be refused (CG-220). */ needsBuilds?: boolean } = $props();
  const lines = $derived(blob.text.replace(/\n$/, '').split('\n'));
  const numbers = $derived(lines.map((_, i) => i + 1).join('\n'));
  const md = $derived(/\.md$/i.test(blob.path) && !blob.binary && !blob.tooLarge);
  let as = $state<'page' | 'text'>('page');

  // Who last changed each line, asked for only when wanted.
  let blame = $state<Blame | null>(null);
  let blameError = $state('');
  let asking = $state(false);
  $effect(() => { void blob.path; void ref; blame = null; blameError = ''; });
  function toggleBlame() {
    if (blame) { blame = null; return; }
    asking = true;
    getBlame(repo, ref, blob.path).then((b) => (blame = b), (e: Error) => (blameError = e.message)).finally(() => (asking = false));
  }
  // One entry for each line: the commit on the first line of its span.
  const marks = $derived.by(() => {
    if (!blame) return [];
    const out: ({ sha: string; who: string; when: string; subject: string } | null)[] = [];
    for (const s of blame.spans) {
      const c = blame.commits[s.sha];
      out.push({ sha: s.sha, who: c?.author ?? '', when: c ? fmtAgo(new Date(c.time)) : '', subject: c?.subject ?? '' });
      for (let i = 1; i < s.lines; i++) out.push(null);
    }
    return out;
  });
  const text = $derived(!blob.binary && !blob.tooLarge);

  // Editing: the whole file in a box, committed to the branch being shown.
  let editing = $state(false);
  let draft = $state('');
  let message = $state('');
  $effect(() => { void blob.path; void ref; editing = false; });
  function edit() { draft = blob.text; message = `Change ${blob.path.split('/').pop()}`; blame = null; editing = true; }
  function commit() {
    const name = blob.path.split('/').pop();
    ask({
      title: `Commit ${name} to ${ref}?`,
      body: `Adds one commit to ${ref} with your change. Builds start as for a push. To take it back later, revert the commit.`,
      command: `edit_file repo=${repo} branch=${ref} path=${blob.path}`,
      confirmLabel: 'Commit',
      changelog: `Changed ${blob.path} on ${ref} of ${repo} in the panel`,
      undo: 'Revert the commit',
      run: () => {
        if (!mode.live) return toast('Committed (demo: nothing changed)', 'info');
        putFile(repo, { branch: ref, path: blob.path, content: draft, message, was: tip ?? '' }).then(() => { editing = false; toast('Committed', 'ok'); reload(); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }
</script>

<Card>
  <div class="c-between">
    <div class="c-row"><strong class="mono c-wrap">{blob.path.split('/').pop()}</strong>
      <span class="muted c-small">{fmtBytes(blob.size, false, true)}{blob.binary || blob.tooLarge ? '' : ` · ${plural(lines.length, 'line')}`}</span></div>
    <div class="c-row">
      {#if md}<Segmented label="Show as" bind:value={as} options={[{ value: 'page', label: 'Page' }, { value: 'text', label: 'Text' }]} />{/if}
      {#if mode.live && text}<Button size="sm" disabled={asking} onclick={() => { as = 'text'; toggleBlame(); }}>{#snippet icon()}<History />{/snippet}{blame ? 'Hide blame' : 'Show blame'}</Button>{/if}
      {#if mode.live && text && tip && !editing}<Button size="sm" variant="ghost" label="Edit" disabled={needsBuilds} title={needsBuilds ? `${ref} only takes commits that passed their builds. Edit on another branch, then open a pull request.` : undefined} onclick={edit}>{#snippet icon()}<Pencil />{/snippet}</Button>{/if}
      {#if mode.live}<Button size="sm" variant="ghost" label="Download" onclick={() => (location.href = rawUrl(repo, ref, blob.path))}>{#snippet icon()}<Download />{/snippet}</Button>{/if}
    </div>
  </div>
  {#if blameError}<p class="c-warn">{blameError}</p>{/if}
  {#if editing}
    <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (message.trim() && draft !== blob.text) commit(); }}>
      <textarea class="c-input mono edit" bind:value={draft} rows={Math.min(Math.max(lines.length + 2, 8), 32)} spellcheck="false" aria-label="The file's text"></textarea>
      <label class="c-field">What changed<input class="c-input" bind:value={message} maxlength="200" /></label>
      <div class="c-row"><Button type="submit" variant="primary" disabled={!message.trim() || draft === blob.text}>Commit…</Button><Button type="button" onclick={() => (editing = false)}>Cancel</Button></div>
    </form>
  {:else if blob.binary}
    <p class="muted">Not a text file. Download it to open it.</p>
  {:else if blob.tooLarge}
    <p class="muted">Too large to show (over 1 MB). Download it to open it.</p>
  {:else if md && as === 'page'}
    <Markdown text={blob.text} folder={blob.path.split('/').slice(0, -1).join('/')} {href} />
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="code" tabindex="0" role="region" aria-label="The file's text">{#if blame}<div class="b" aria-label="Who last changed each line">{#each marks as m, i (i)}{#if m}<a class="top" href={gitHref({ repo, tab: 'commit', sha: m.sha })} title={m.subject}><span class="who">{m.who}</span><span class="when">{m.when}</span></a>{:else}<span>&nbsp;</span>{/if}{/each}</div>{/if}<pre class="n" aria-hidden="true">{numbers}</pre><pre class="t">{blob.text}</pre></div>
  {/if}
</Card>

<style>
  .edit { width: 100%; font-size: 0.834rem; line-height: 1.55; white-space: pre; overflow-x: auto; tab-size: 4; }
  .code { display: flex; overflow-x: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); font-family: var(--font-mono); font-size: 0.834rem; line-height: 1.55; }
  pre { margin: 0; padding: 12px; }
  .n { color: var(--text-faint); text-align: right; user-select: none; border-right: 1px solid var(--border); flex: none; }
  .t { flex: 1; }
  .b { flex: none; width: 210px; padding: 12px 0; border-right: 1px solid var(--border); font-family: var(--font-sans, inherit); font-size: 0.75rem; }
  .b > * { display: flex; gap: 8px; height: calc(0.834rem * 1.55); padding: 0 10px; align-items: center; color: var(--text-muted); text-decoration: none; white-space: nowrap; }
  .b .top { border-top: 1px solid var(--border); }
  .b .top:first-child { border-top: 0; }
  .b .top:hover .who { text-decoration: underline; }
  .b .who { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; color: var(--text); }
  @media (max-width: 639px) { .b { width: 120px; } .b .when { display: none; } }
</style>
