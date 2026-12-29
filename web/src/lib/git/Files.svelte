<script lang="ts">
  // A folder at a ref (or a file, when the path is one): the last change to
  // each entry, its README, and how to clone the repository.
  import { fmtBytes } from '../format';
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Menu from '../components/Menu.svelte';
  import BuildBadge from './BuildBadge.svelte';
  import CloneNote from './CloneNote.svelte';
  import FileView from './FileView.svelte';
  import Markdown from './Markdown.svelte';
  import RefPicker from './RefPicker.svelte';
  import { archiveUrl, getBlob, getBuildSettings, getCommits, getLast, getMirror, getTreeOrFile, type Blob, type Commit, type Repo, type Tree } from './api';
  import { pushMode, type BuildRun, type BuildSettings } from './builds';
  import { place, ruleWords, type MirrorView } from './mirror';
  import { gitHref, pathTrail } from './diff';
  import { ApiError, has, mode } from '../api.svelte';
  import { fmtAgo, fmtDayTime } from '../time.svelte';
  import { Download, File, FileText, Folder, FolderGit2 } from '../icons';

  let { repo, ref, path, runs }: { repo: Repo; ref: string; path: string; runs: BuildRun[] } = $props();

  type View = { tree: Tree; readme?: Blob } | { file: Blob };

  async function load(name: string, ref: string, path: string): Promise<View> {
    try {
      const tree = await getTreeOrFile(name, ref, path);
      if ('file' in tree) return { file: await getBlob(name, ref, path) };
      const r = tree.entries.find((e) => e.type === 'file' && /^readme(\.md|\.txt)?$/i.test(e.name));
      const readme = r ? await getBlob(name, ref, path ? `${path}/${r.name}` : r.name).catch(() => undefined) : undefined;
      return { tree, readme };
    } catch (e) {
      // A file's path, as an older gateway answers it: show the file.
      if (e instanceof ApiError && e.status === 400 && path) return { file: await getBlob(name, ref, path) };
      throw e;
    }
  }

  const view = $derived(load(repo.name, ref, path));
  // What changed each entry can take a moment in a long history, so the
  // list doesn't wait for it.
  let last = $state<Record<string, { sha: string; subject: string; time: string }>>({});
  let tip = $state<Commit | null>(null);
  $effect(() => {
    const want = `${repo.name}\n${ref}\n${path}`;
    const same = () => want === `${repo.name}\n${ref}\n${path}`;
    last = {};
    // Only a folder has entries to date: a file's page doesn't ask.
    const [name, at, where] = [repo.name, ref, path];
    view.then((v) => 'tree' in v && same() && getLast(name, at, where).then((l) => same() && (last = l), () => {}), () => {});
    getCommits(repo.name, ref, path).then((l) => same() && (tip = l[0] ?? null), () => {});
  });
  const tipRun = $derived(tip ? runs.find((b) => b.commit === tip!.sha) : undefined);

  let settings = $state<BuildSettings | null>(null);
  let mirror = $state<MirrorView | null>(null);
  $effect(() => {
    if (has('builds') || !mode.live) getBuildSettings(repo.name).then((s) => (settings = s), () => {});
    getMirror(repo.name).then((m) => (mirror = m), () => {});
  });

  const href = (p: string) => gitHref({ repo: repo.name, tab: 'files', ref, path: p || undefined });
  const icons = { folder: Folder, file: FileText, link: File, submodule: FolderGit2 };
  const PUSH = { off: 'By hand', wait: 'On every push', wake: 'On every push, waking the server' };
  const PROTECT = { default: "can't be rewritten", all: 'No branch can be rewritten', off: 'Nothing' };
</script>

<div class="c-side" style="--side: 290px">
  <div class="c-stack">
    <div class="c-between">
      <RefPicker {repo} {ref} tab="files" />
      {#if mode.live}
        <Menu label="Download {ref}" items={[{ label: 'Download as .zip', icon: Download, run: () => (location.href = archiveUrl(repo.name, ref, 'zip')) }, { label: 'Download as .tar.gz', icon: Download, run: () => (location.href = archiveUrl(repo.name, ref, 'tar.gz')) }]} />
      {/if}
    </div>
    {#if path}
      <nav class="trail mono" aria-label="Path"><a href={href('')}>{repo.name}</a>{#each pathTrail(path) as p (p.path)}<span class="faint">/</span><a href={href(p.path)}>{p.name}</a>{/each}</nav>
    {/if}
    {#if tip}
      <div class="tip">
        <a class="c-trim" href={gitHref({ repo: repo.name, tab: 'commit', sha: tip.sha })}>{tip.subject}</a>
        <span class="muted c-small" title={fmtDayTime(new Date(tip.time))}>{tip.author} · {fmtAgo(new Date(tip.time))}</span>
        <span class="c-end">{#if tipRun}<a href={gitHref({ repo: repo.name, tab: 'build', build: tipRun.id })}><BuildBadge state={tipRun.state} /></a>{/if}<code class="faint">{tip.sha.slice(0, 8)}</code></span>
      </div>
    {/if}

    {#await view}
      <p class="muted">Loading…</p>
    {:then v}
      {#if 'file' in v}
        <FileView repo={repo.name} {ref} blob={v.file} {href} needsBuilds={!!settings?.require && ref === repo.defaultBranch} tip={repo.mayChange !== false ? repo.branches.find((b) => b.name === ref)?.commit : undefined} />
      {:else}
        <Card>
          <div class="c-scroll"><table class="c-table" style="--min-table: 0">
            <thead><tr><th scope="col">Name</th><th scope="col" class="sub">Last change</th><th scope="col" class="r">When</th></tr></thead>
            <tbody>
              {#each v.tree.entries as e (e.name)}
                {@const Icon = icons[e.type]}
                {@const l = last[e.name]}
                <tr>
                  <th scope="row"><span class="n"><span class={e.type === 'folder' ? 'fo' : 'fi'}><Icon size={16} /></span>
                    {#if e.type === 'submodule'}<code>{e.name}</code><span class="faint c-small">another repository</span>
                    {:else}<a href={href(path ? `${path}/${e.name}` : e.name)} title={e.type === 'file' ? fmtBytes(e.size, false, true) : undefined}><code>{e.name}</code></a>{/if}</span></th>
                  <td class="sub">{#if l}<a href={gitHref({ repo: repo.name, tab: 'commit', sha: l.sha })}>{l.subject}</a>{/if}</td>
                  <td class="r nw" title={l ? fmtDayTime(new Date(l.time)) : undefined}>{l ? fmtAgo(new Date(l.time)) : ''}</td>
                </tr>
              {:else}
                <tr><td colspan="3">This folder is empty.</td></tr>
              {/each}
            </tbody>
          </table></div>
        </Card>
        {#if v.readme && !v.readme.binary && !v.readme.tooLarge}
          <Card>
            <p class="c-note"><FileText /><code>{v.readme.path.split('/').pop()}</code></p>
            {#if /\.txt$/i.test(v.readme.path)}<pre class="plain">{v.readme.text}</pre>{:else}<Markdown text={v.readme.text} folder={path} {href} />{/if}
          </Card>
        {/if}
      {/if}
    {:catch e}
      <p class="c-warn"><CodeText text={e.message} /></p>
    {/await}
  </div>

  <aside class="c-stack">
    <Card title="Clone this repository">
      <CodeLine text={`git clone ${repo.cloneUrl}`} label="Copy clone command" />
      <p class="muted c-small">Use an access token as the password. Create one on the <a class="c-link" href="#/git">Repositories</a> page.</p>
      <CloneNote {repo} />
    </Card>
    <Card>
      <div>
        <h2 class="c-eyebrow">About</h2>
        {#if repo.description}<p class="desc">{repo.description}</p>{/if}
        <dl class="c-facts">
          <div><dt>Default branch</dt><dd><code>{repo.defaultBranch}</code></dd></div>
          {#if repo.protect}<div><dt>Protected</dt><dd>{#if repo.protect === 'default'}<code>{repo.defaultBranch}</code>{' '}{/if}{PROTECT[repo.protect]}</dd></div>{/if}
          {#if settings}<div><dt>Builds</dt><dd>{PUSH[pushMode(settings)]}</dd></div>{/if}
          {#if mirror}<div><dt>Copy on {mirror.repo?.url ? place(mirror.repo.url) : 'GitHub'}</dt><dd>{#if mirror.repo?.url}<a href={mirror.repo.url} target="_blank" rel="noreferrer noopener">{ruleWords(mirror.repo.mode || mirror.default.mode, mirror.repo.hours || mirror.default.hours || 6)}</a>{:else}Not set up{/if}</dd></div>{/if}
          <div><dt>Size</dt><dd>{fmtBytes(repo.size, false, true)}</dd></div>
        </dl>
      </div>
    </Card>
  </aside>
</div>

<style>
  .trail { display: flex; flex-wrap: wrap; gap: 8px; font-size: 0.9rem; }
  a { color: inherit; text-decoration: none; } a:hover { text-decoration: underline; }
  .tip { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; padding: 12px 16px; border-radius: var(--radius); background: var(--surface-2); border: 1px solid var(--border); }
  .tip > a { font-weight: 600; max-width: 100%; } .tip .c-end { margin-left: auto; }
  .n { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; } .fo, .fi { display: inline-flex; color: var(--text-muted); } .fo { color: var(--accent); }
  .nw { white-space: nowrap; }
  .plain { white-space: pre-wrap; overflow-wrap: anywhere; margin: 0; font-family: inherit; line-height: 1.55; }
  .desc { margin: 10px 0 4px; }
  @media (max-width: 639px) { .sub { display: none; } }
</style>
