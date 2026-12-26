<script lang="ts">
  // The sidebar's History tab: transfers and changes of one thing, as far
  // back as the lists the page has go.
  import { fmtDayTime } from '../time.svelte';
  import { live } from '../state/live.svelte';
  import { names } from './files';
  import type { Transfer } from './transfers';
  let { path, history }: { /** '' for several things. */ path: string; history: Transfer[] } = $props();
  const rows = $derived(!path ? [] : [
    ...history.filter((t) => t.path === path).map((t) => ({ at: new Date(t.at), who: t.who, what: `${t.received ? 'Received' : 'Sent'} over ${t.via === 'Panel' ? 'this panel' : t.via}${t.failed ? ' (failed)' : ''}` })),
    // The panel's own transfers are in both.
    ...live.changelog.filter((c) => names(c.what, path) && !/^(Uploaded|Downloaded) /.test(c.what)).map((c) => ({ at: c.at, who: c.who, what: c.what })),
  ].sort((a, b) => b.at.getTime() - a.at.getTime()).slice(0, 30));
</script>

{#if !path}<p class="c-small muted">Select one thing to see its history.</p>
{:else if rows.length}
  <ul class="c-list">
    {#each rows as r}<li><div class="c-item"><span>{r.what}</span><span>{r.who}, {fmtDayTime(r.at)}</span></div></li>{/each}
  </ul>
{:else}<p class="c-small muted">No recent transfers or changes.</p>{/if}
<p class="c-small faint">Recent entries only. See <a class="c-link" href="#/activity">Activity</a> and <a class="c-link" href="#/files">File transfer</a>.</p>

<style>
  .c-item > :first-child { font-weight: 500; font-size: 0.9rem; }
</style>
