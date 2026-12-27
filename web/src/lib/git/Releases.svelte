<script lang="ts">
  // A repository's releases, newest first, with their files.
  import AurDialog from './AurDialog.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import CodeText from './CodeText.svelte';
  import Markdown from './Markdown.svelte';
  import ReleaseDialog from './ReleaseDialog.svelte';
  import { mode } from '../api.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { fmtBytes } from '../format';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { Download, Pencil, Plus, Trash2, Upload } from '../icons';
  import { getMirror, type Repo } from './api';
  import { confirmGit } from './actions';
  import { aurPage } from './aur';
  import { gitHref } from './diff';
  import { gitData, reload } from './state.svelte';
  import { addReleaseFile, listReleases, releaseFileUrl, releaseToGitHub, type Release } from './releases';

  let { repo, mayChange }: { repo: Repo; mayChange: boolean } = $props();
  let list = $state.raw<Release[] | null>(null);
  let error = $state('');
  let github = $state(false);
  let open = $state(false);
  let editing = $state.raw<Release | null>(null);
  /** What is being sent: the release, and how far in percent. */
  let sending = $state<{ id: string; name: string; pct: number } | null>(null);
  let publishing = $state('');
  /** The AUR package being looked over. */
  let aur = $state.raw<{ release: Release | null; name: string }>({ release: null, name: '' });
  let aurOpen = $state(false);
  let picker: HTMLInputElement | undefined = $state();
  let into: Release | null = null;

  $effect(() => {
    void gitData.v;
    listReleases(repo.name).then((l) => ((list = l), (error = '')), (e: Error) => (error = e.message));
    getMirror(repo.name).then((m) => (github = !!m.repo?.url && (m.repo.mode || m.default.mode) !== 'off'), () => {});
  });

  function edit(r: Release | null) {
    editing = r;
    open = true;
  }
  function pick(r: Release) {
    into = r;
    picker?.click();
  }
  async function send(files: File[]) {
    const r = into;
    if (!r || !files.length) return;
    if (!mode.live) return toast('Demo: nothing was sent', 'info');
    try {
      for (const f of files) {
        sending = { id: r.id, name: f.name, pct: 0 };
        await addReleaseFile(repo.name, r.id, f, (n) => { if (sending && f.size) sending.pct = Math.round((100 * n) / f.size); });
      }
      toast(files.length === 1 ? `Added ${files[0].name}` : `Added ${files.length} files`, 'ok');
    } catch (e) {
      toast((e as Error).message, 'warn');
    }
    sending = null;
    reload();
  }
  const del = (r: Release) => confirmGit({ action: 'git_release_delete', args: { name: repo.name, id: r.id, tag: r.tag } }, reload);
  const delFile = (r: Release, file: string) => confirmGit({ action: 'git_release_file_delete', args: { name: repo.name, id: r.id, tag: r.tag, file } }, reload);

  function toGitHub(r: Release) {
    ask({
      title: `Publish ${r.tag} on GitHub?`,
      body: 'Sends the tag, the release and any missing files. Nothing there is overwritten or deleted.',
      command: `release_to_github repo=${repo.name} tag=${r.tag}`,
      confirmLabel: 'Publish',
      changelog: `Published ${repo.name} ${r.tag} on GitHub`,
      run: () => {
        if (!mode.live) return toast('Demo: nothing was published', 'info');
        publishing = r.id;
        releaseToGitHub(repo.name, r.id).then(() => toast('It is on GitHub', 'ok'), (e) => toast(String(e?.message ?? e), 'warn')).finally(() => { publishing = ''; reload(); });
      },
    });
  }
</script>

<div class="c-between">
  <p class="muted">A tag with notes and files. A build can make one with <code>release:</code> in its pipeline.</p>
  {#if mayChange && !repo.empty}<Button variant="primary" onclick={() => edit(null)}>{#snippet icon()}<Plus />{/snippet}New release</Button>{/if}
</div>

{#if error}<p class="c-warn"><CodeText text={error} /></p>
{:else if !list}<p class="muted">Loading…</p>
{:else}
  {#each list as r (r.id)}
    <Card>
      <div class="c-between">
        <div class="c-tight">
          <h2>{r.title} {#if r.draft}<Badge tone="warn">Draft</Badge>{:else if r.latest}<Badge tone="ok">Latest</Badge>{/if}{#if r.prerelease} <Badge>Pre-release</Badge>{/if}</h2>
          <p class="muted c-small">{#if r.draft || r.tagGone}<code>{r.tag}</code>{:else}<a href={gitHref({ repo: repo.name, tab: 'files', ref: r.tag })}><code>{r.tag}</code></a>{/if}
            · <span title={fmtDayTime(new Date(r.published ?? r.created))}>{r.published ? 'released' : 'made'} {fmtAgo(new Date(r.published ?? r.created))}</span> by {r.who}{#if r.build}{' · '}<a href={gitHref({ repo: repo.name, tab: 'build', build: r.build })}>its build</a>{/if}{#if r.github?.url}{' · '}<a href={r.github.url} target="_blank" rel="noreferrer noopener">on GitHub</a>{/if}</p>
        </div>
        {#if mayChange}<div class="c-end">
          {#if r.draft}<Button size="sm" variant="primary" onclick={() => edit(r)}>Look over and publish…</Button>
          {:else}<Button size="sm" variant="ghost" label="Edit…" aria-label="Edit the release {r.tag}" onclick={() => edit(r)}>{#snippet icon()}<Pencil />{/snippet}</Button>{/if}
          {#if github && !r.draft && (!r.github?.url || r.github.error)}<Button size="sm" disabled={publishing === r.id} onclick={() => toGitHub(r)}>{publishing === r.id ? 'Publishing…' : r.github?.error ? 'Try GitHub again…' : 'Publish on GitHub…'}</Button>{/if}
          <Button size="sm" variant="danger" label="Delete…" aria-label="Delete the release {r.tag}" onclick={() => del(r)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
        </div>{/if}
      </div>
      {#if r.tagGone}<p class="c-warn c-small">Its tag was deleted. The files are kept.</p>{:else if r.tagMoved}<p class="c-warn c-small">Its tag has moved to another commit since the release.</p>{/if}
      {#if r.github?.error}<p class="c-warn c-small">Not fully on GitHub: <CodeText text={r.github.error} /></p>{/if}
      {#if r.notes.trim()}<Markdown text={r.notes} href={(p) => gitHref({ repo: repo.name, tab: 'files', ref: r.tagGone || r.draft ? repo.defaultBranch : r.tag, path: p })} />{/if}
      {#if r.files.length}
        <ul class="c-list">
          {#each r.files as f (f.id)}
            <li><div class="c-item"><span>{f.name}</span><span>{fmtBytes(f.size, false, true)} · SHA-256 <code title={f.sha256}>{f.sha256.slice(0, 16)}…</code></span></div>
              <div class="c-end">
                {#if mode.live}<Button size="sm" variant="ghost" label="Download" aria-label="Download {f.name}" onclick={() => (location.href = releaseFileUrl(repo.name, r.id, f.name))}>{#snippet icon()}<Download />{/snippet}</Button>{/if}
                {#if mayChange}<Button size="sm" variant="danger" label="Delete…" aria-label="Delete {f.name}" onclick={() => delFile(r, f.name)}>{#snippet icon()}<Trash2 />{/snippet}</Button>{/if}
              </div></li>
          {/each}
        </ul>
      {/if}
      {#if r.aur?.length}
        <h3 class="c-eyebrow">AUR packages</h3>
        <ul class="c-list">
          {#each r.aur as p (p.name)}
            <li><div class="c-item"><span>{p.name} {p.version}</span><span>{#if p.submitted}<a href={aurPage(p.name)} target="_blank" rel="noreferrer noopener">Submitted</a> {fmtAgo(new Date(p.submitted))} by {p.who}{:else}Not submitted from here{/if}</span></div>
              {#if mayChange && !p.submitted}<div class="c-end"><Button size="sm" aria-label="Check {p.name} and submit it to the AUR" onclick={() => { aur = { release: r, name: p.name }; aurOpen = true; }}>Check and submit…</Button></div>{/if}</li>
          {/each}
        </ul>
      {/if}
      {#if mayChange}<div class="c-row"><Button size="sm" variant="ghost" disabled={!!sending} onclick={() => pick(r)}>{#snippet icon()}<Upload />{/snippet}Add files</Button>{#if sending?.id === r.id}<span class="muted c-small" role="status">Sending {sending.name}: {sending.pct}%</span>{/if}</div>{/if}
    </Card>
  {:else}
    <Card><p class="muted">No releases yet.</p></Card>
  {/each}
{/if}

<input bind:this={picker} type="file" multiple hidden onchange={(e) => { const l = [...(e.currentTarget.files ?? [])]; e.currentTarget.value = ''; void send(l); }} />
<ReleaseDialog bind:open {repo} old={editing} {github} />
<AurDialog bind:open={aurOpen} repo={repo.name} release={aur.release} name={aur.name} />

<style>
  h2 { font-size: 1.134rem; font-weight: 600; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; overflow-wrap: anywhere; }
</style>
