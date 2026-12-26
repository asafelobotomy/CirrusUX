<script lang="ts">
  // One commit: its message and, per file, a unified diff.
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import BuildBadge from './BuildBadge.svelte';
  import type { BuildRun } from './builds';
  import { commitRun } from './results';
  import { countWords } from './people';
  import { getCommit } from './api';
  import { gitHref, parsePatch } from './diff';
  import { fmtDayTime } from '../time.svelte';

  let { repo, sha, runs }: { repo: string; sha: string; runs: BuildRun[] } = $props();
  const detail = $derived(getCommit(repo, sha));
  const run = $derived(commitRun(runs, sha));
  const words = { added: 'Added', deleted: 'Deleted', modified: 'Changed', renamed: 'Renamed' };
  const tones = { added: 'ok', deleted: 'bad', modified: 'info', renamed: 'neutral' } as const;
</script>

{#await detail}
  <p class="muted">Loading…</p>
{:then d}
  {@const [subject, ...rest] = d.message.split('\n')}
  <Card>
    <div class="c-between"><h2>{subject}</h2>{#if run}<a href={gitHref({ repo, tab: 'build', build: run.id })}><BuildBadge state={run.state} /></a>{/if}</div>
    {#if rest.join('\n').trim()}<pre class="msg">{rest.join('\n').trim()}</pre>{/if}
    <p class="muted c-small c-wrap">{d.author} ({d.email}) · {fmtDayTime(new Date(d.time))} · <code>{d.sha.slice(0, 12)}</code>{#each d.parents as p (p)}{' · after '}<a class="c-link" href={gitHref({ repo, tab: 'commit', sha: p })}><code>{p.slice(0, 8)}</code></a>{/each}</p>
  </Card>
  <h2 class="c-eyebrow">{countWords(d.files.length, 'file', 'files')} changed</h2>
  {#if d.truncated}
    <p class="c-warn c-small">This commit is large, so only part of it is shown. Clone it to see all of it.</p>
  {/if}
  {#each d.files as f (f.path)}
    <Card pad={false}>
      <header class="fh c-row">
        <Badge tone={tones[f.change]}>{words[f.change]}</Badge>
        <strong class="mono path">{f.oldPath ? `${f.oldPath} to ${f.path}` : f.path}</strong>
        <span class="spacer"></span>
        <span class="num c-small"><span class="plus">+{f.added}</span> <span class="minus">−{f.removed}</span></span>
      </header>
      {#if f.binary}
        <p class="muted note">Not a text file.</p>
      {:else}
        {@const lines = parsePatch(f.patch)}
        {#if lines.length}
          <div class="diff" role="table" aria-label="Changes to {f.path}">
            {#each lines as l, i (i)}
              <div class="l {l.kind}" role="row">
                <span class="o" role="cell">{l.old ?? ''}</span><span class="nn" role="cell">{l.new ?? ''}</span><span class="tx" role="cell"><span class="sign" aria-hidden="true">{l.kind === 'add' ? '+' : l.kind === 'del' ? '−' : ' '}</span>{l.text}</span>
              </div>
            {/each}
          </div>
        {:else}
          <p class="muted note">No line changes (a mode change or an empty file).</p>
        {/if}
      {/if}
    </Card>
  {/each}
{:catch e}
  <p class="c-warn"><CodeText text={e.message} /></p>
{/await}

<style>
  .c-between h2 { font-size: 1.15rem; overflow-wrap: anywhere; }
  .msg { white-space: pre-wrap; font-family: inherit; margin: 0; line-height: 1.55; }
  .fh { padding: 10px var(--space-4); border-bottom: 1px solid var(--border); }
  .path { overflow-wrap: anywhere; }
  .spacer { flex: 1; }
  .plus { color: var(--ok); }
  .minus { color: var(--bad); }
  .note { padding: var(--space-4); }
  .diff { font-family: var(--font-mono); font-size: 0.8rem; line-height: 1.5; overflow-x: auto; }
  .l { display: grid; grid-template-columns: 3.5em 3.5em 1fr; min-width: max-content; }
  .o, .nn { color: var(--text-faint); text-align: right; padding: 0 8px; user-select: none; }
  .tx { white-space: pre; padding-right: 12px; }
  .sign { display: inline-block; width: 1.2em; color: var(--text-faint); user-select: none; }
  .add { background: color-mix(in srgb, var(--ok) 14%, transparent); }
  .del { background: color-mix(in srgb, var(--bad) 14%, transparent); }
  .hunk { background: var(--surface-2); color: var(--text-muted); }
  .hunk .tx { padding-left: 8px; }
</style>
