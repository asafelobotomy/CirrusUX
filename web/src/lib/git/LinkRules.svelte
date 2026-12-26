<script lang="ts">
  // Link rules: words in commit messages that become links to a tracker
  // or a wiki elsewhere (docs/GIT.md "Links in messages").
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { confirmGit } from './actions';
  import { reload } from './state.svelte';
  import { formatRules, parseRules, ruleOK } from './links';
  import type { Repo } from './api';

  let { repo, mayChange }: { repo: Repo; mayChange: boolean } = $props();
  const now = $derived((repo.links ?? []).map((r) => `${r.prefix} ${r.url}`).join('\n'));
  let typed = $state('');
  $effect(() => { typed = now; });
  const rules = $derived(parseRules(typed));
  const ok = $derived(rules.length <= 10 && rules.every(ruleOK) && new Set(rules.map((r) => r.prefix.toLowerCase())).size === rules.length);
  const changed = $derived(formatRules(rules) !== formatRules(repo.links ?? []));
  const save = () => confirmGit({ action: 'git_links', args: { name: repo.name, links: formatRules(rules) } }, reload);
</script>

<Card title="Links in messages" subtitle="Words in commit messages and to-dos that become links." info="#12 always links to this repository's pull request 12. A rule adds more: with TICKET- and an address, TICKET-12 opens that address with 12 in place of <num>. Only how the panel shows text changes, never a commit.">
  <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (ok && changed) save(); }}>
    <label class="c-field">One rule a line: a prefix, a space, an address with &lt;num&gt;
      <textarea class="c-input mono" rows="3" bind:value={typed} placeholder="TICKET- https://tracker.example.com/browse/TICKET-<num>" spellcheck="false" disabled={!mayChange}></textarea>
    </label>
    {#if !ok}<p class="c-warn c-small">Up to 10 rules. A prefix starts with a letter; an address starts with https:// and has &lt;num&gt; once.</p>{/if}
    {#if mayChange}<div><Button type="submit" disabled={!ok || !changed}>Save…</Button></div>{/if}
  </form>
</Card>
