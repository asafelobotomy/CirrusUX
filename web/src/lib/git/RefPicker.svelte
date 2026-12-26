<script lang="ts">
  // Which branch or tag is shown.
  import { gitHref } from './diff';
  import type { Repo } from './api';
  import { plural } from './people';
  let { repo, ref, tab }: { repo: Repo; ref: string; tab: 'files' | 'commits' } = $props();
  const known = $derived(repo.branches.some((b) => b.name === ref) || repo.tags.some((t) => t.name === ref));
</script>

<div class="c-row">
  <select class="c-input mono" value={ref} onchange={(e) => (location.hash = gitHref({ repo: repo.name, tab, ref: e.currentTarget.value }))} aria-label="Branch or tag">
    <optgroup label="Branches">{#each repo.branches as b (b.name)}<option value={b.name}>{b.name}</option>{/each}</optgroup>
    {#if repo.tags.length}<optgroup label="Tags">{#each repo.tags as t (t.name)}<option value={t.name}>{t.name}</option>{/each}</optgroup>{/if}
    {#if !known}<option value={ref}>{ref}</option>{/if}
  </select>
  <span class="muted c-small">{plural(repo.branches.length, 'branch', 'branches')} · {plural(repo.tags.length, 'tag')}</span>
</div>

<style>select { max-width: 260px; }</style>
