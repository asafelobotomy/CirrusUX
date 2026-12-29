<script lang="ts">
  // Search the files of every repository, as they are on each default
  // branch: the words as typed, in any case, and file names too.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeText from './CodeText.svelte';
  import { searchCode, type Found } from './api';
  import { gitHref } from './diff';
  import { plural } from './people';
  import { Search } from '../icons';

  let q = $state('');
  let asked = $state('');
  let found = $state<Found | null>(null);
  let error = $state('');
  let busy = $state(false);

  function run() {
    const words = q.trim();
    if (words.length < 2 || busy) return;
    busy = true;
    searchCode(words).then((f) => ((found = f), (error = ''), (asked = words)), (e: Error) => ((error = e.message), (found = null))).finally(() => (busy = false));
  }
  const clear = () => { q = ''; found = null; error = ''; };
  const total = $derived(found?.repos.reduce((n, r) => n + r.matches.length, 0) ?? 0);
</script>

<Card title="Search" subtitle="Looks in every repository's default branch, and in file names.">
  <form class="c-row" onsubmit={(e) => { e.preventDefault(); run(); }}>
    <input class="c-input grow" bind:value={q} maxlength="200" placeholder="Words to find" aria-label="Words to find" spellcheck="false" autocomplete="off" />
    <Button type="submit" variant="primary" disabled={q.trim().length < 2 || busy}>{#snippet icon()}<Search />{/snippet}{busy ? 'Searching…' : 'Search'}</Button>
    {#if found || error}<Button type="button" onclick={clear}>Clear</Button>{/if}
  </form>
  {#if error}
    <p class="c-warn"><CodeText text={error} /></p>
  {:else if found}
    <p class="muted c-small" aria-live="polite">
      {total ? `${plural(total, 'match', 'matches')} for “${asked}” in ${plural(found.repos.length, 'repository', 'repositories')}.` : `Nothing found for “${asked}”.`}
      {found.partial ? ' Time ran out before every repository was read.' : ''}
    </p>
    {#each found.repos as r (r.repo)}
      <section>
        <h3><a href={gitHref({ repo: r.repo, tab: 'files' })}>{r.repo}</a></h3>
        <ul>
          {#each r.matches as m, i (i)}
            <li><a href={gitHref({ repo: r.repo, tab: 'files', ref: r.branch || r.commit, path: m.path })}><span class="path">{m.path}{m.line ? `:${m.line}` : ''}</span>{#if m.line}<code>{m.text}</code>{:else}<span class="muted">File name</span>{/if}</a></li>
          {/each}
        </ul>
        {#if r.more}<p class="muted c-small">More matches aren't listed. Add a word to narrow it.</p>{/if}
      </section>
    {/each}
  {/if}
</Card>

<style>
  .grow { flex: 1; min-width: 0; }
  section { margin-top: 14px; }
  h3 { margin: 0 0 6px; font-family: var(--font-mono); font-size: 0.934rem; }
  h3 a { color: inherit; text-decoration: none; } h3 a:hover { text-decoration: underline; }
  ul { list-style: none; margin: 0; padding: 0; border: 1px solid var(--border); border-radius: var(--radius-sm); overflow: hidden; }
  li + li { border-top: 1px solid var(--border); }
  li a { display: flex; gap: 14px; align-items: baseline; padding: 7px 12px; color: inherit; text-decoration: none; font-size: 0.834rem; }
  li a:hover { background: var(--hover); }
  .path { flex: none; max-width: 45%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--font-mono); color: var(--text-muted); }
  code { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; background: none; padding: 0; }
</style>
