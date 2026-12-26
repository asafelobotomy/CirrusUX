<script lang="ts">
  // The last year of commits in every repository, with what stands out.
  import Card from '../components/Card.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Heatmap from './Heatmap.svelte';
  import { today } from './activity.svelte';
  import { calendar, countWords, figures, plural, span, type GitActivity } from './people';
  let { data }: { data: GitActivity } = $props();
  let who = $state<'all' | 'me'>('all');
  const mine = $derived(who === 'me');
  const s = $derived(span(today()));
  const weeks = $derived(calendar(data.days, s.from, s.to, mine));
  const f = $derived(figures(data.days, s.from, s.to, today(), mine));
  const label = $derived(`${plural(f.total, 'commit')} in the last year${f.month ? `, most in ${f.month.name}` : ''}`);
</script>

<Card title="Commits in the last year" subtitle="Across {data.repos.length === 1 ? 'your repository' : 'all your repositories'}. The stronger the colour, the more commits that day.">
  {#snippet actions()}<Segmented bind:value={who} options={[{ value: 'all', label: 'Everyone' }, { value: 'me', label: 'Only me' }]} label="Whose commits" />{/snippet}
  <div class="two">
    <Heatmap {weeks} {label} />
    <div class="facts">
      <div class="c-stat"><strong>{plural(f.week, 'commit')}</strong><span>in the last seven days</span></div>
      {#if f.month}<div class="c-stat"><strong>{f.month.name}</strong><span>busiest month, {plural(f.month.n, 'commit')}</span></div>{/if}
      {#if f.quiet}<div class="c-stat"><strong>{countWords(f.quiet.weeks, 'week')}</strong><span>with nothing, around {f.quiet.month}</span></div>{/if}
      {#if mine && !f.total}<p class="muted c-small">Nothing counts as yours yet. <a href="#/git-profile">Say which addresses you commit with</a>.</p>{/if}
    </div>
  </div>
</Card>

<style>
  .two { display: flex; gap: 20px 28px; flex-wrap: wrap; }
  .two > :global(.wrap) { flex: 0 1 auto; max-width: 100%; }
  .facts { flex: 1 1 180px; display: flex; flex-flow: column wrap; gap: 14px 28px; }
  .facts strong { font-size: 1.067rem; }
  @media (max-width: 1099px) { .facts { flex-direction: row; } }
</style>
