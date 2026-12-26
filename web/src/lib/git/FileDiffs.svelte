<script lang="ts">
  // The changes of a commit or a pull request: per file, a unified diff.
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import { countWords } from './people';
  import type { FileDiff } from './api';
  import { parsePatch } from './diff';

  let { files, truncated, what }: { files: FileDiff[]; truncated: boolean; /** "This commit", for the note when it is cut short. */ what: string } = $props();
  const words = { added: 'Added', deleted: 'Deleted', modified: 'Changed', renamed: 'Renamed' };
  const tones = { added: 'ok', deleted: 'bad', modified: 'info', renamed: 'neutral' } as const;
  const added = $derived(files.reduce((n, f) => n + f.added, 0));
  const removed = $derived(files.reduce((n, f) => n + f.removed, 0));
</script>

<h2 class="c-eyebrow">{countWords(files.length, 'file', 'files')} changed{#if files.length > 1}{' · '}<span class="plus">+{added}</span> <span class="minus">−{removed}</span>{/if}</h2>
{#if truncated}
  <p class="c-warn c-small">{what} is large, so only part of it is shown. Clone it to see all of it.</p>
{/if}
{#each files as f (f.path)}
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

<style>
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
