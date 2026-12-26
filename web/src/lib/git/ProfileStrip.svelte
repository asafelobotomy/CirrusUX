<script lang="ts">
  // Who you are on Cirrus Git, in one row.
  import { mode } from '../api.svelte';
  import { ChevronRight } from '../icons';
  import { myName } from './activity.svelte';
  import { plural, type Figures } from './people';
  let { f }: { f: Figures } = $props();
</script>

<section class="strip" aria-label="You on Cirrus Git">
  <span class="av" aria-hidden="true">{myName().trim()[0]?.toUpperCase() ?? '?'}</span>
  <div class="who"><strong>{myName()}</strong><span class="c-trim">{#if mode.user}<code>{mode.user}</code> on Cirrus Git{:else}On Cirrus Git{/if}</span></div>
  <div class="c-stat"><strong>{f.year.toLocaleString('en-GB')}</strong><span>commits this year</span></div>
  <div class="c-stat"><strong>{plural(f.run, 'day')}</strong><span>current run</span></div>
  <div class="c-stat"><strong>{f.weekday || 'None yet'}</strong><span>busiest day</span></div>
  <a class="open" href="#/git-profile">Open your profile <ChevronRight size={16} /></a>
</section>

<style>
  .strip { display: flex; align-items: center; gap: 18px 28px; flex-wrap: wrap; padding: 18px 22px; border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--card-bg, var(--surface)); }
  .av { flex: none; display: grid; place-items: center; width: 48px; height: 48px; border-radius: 50%; background: var(--accent-soft); color: var(--accent); font-size: 1.334rem; font-weight: 700; }
  .who { flex: 1 1 200px; min-width: 0; display: flex; flex-direction: column; gap: 2px; margin-left: -10px; }
  .who strong { font-size: 1.134rem; } .who span { color: var(--text-muted); font-size: 0.867rem; }
  .c-stat { flex: 0 1 130px; }
  .c-stat strong { font-size: 1.2rem; }
  .open { display: inline-flex; align-items: center; gap: 8px; min-height: 38px; padding: 0 14px; border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--surface-2); color: var(--text); font-weight: 600; font-size: 0.934rem; text-decoration: none; }
  .open:hover { background: var(--surface-3); }
</style>
