<script lang="ts">
  import { fmtBytes } from '../format';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Markdown from './Markdown.svelte';
  import { rawUrl, type Blob } from './api';
  import { mode } from '../api.svelte';
  import { plural } from './people';
  import { Download } from '../icons';

  let { repo, ref, blob, href }: { repo: string; ref: string; blob: Blob; href: (path: string) => string } = $props();
  const lines = $derived(blob.text.replace(/\n$/, '').split('\n'));
  const numbers = $derived(lines.map((_, i) => i + 1).join('\n'));
  const md = $derived(/\.md$/i.test(blob.path) && !blob.binary && !blob.tooLarge);
  let as = $state<'page' | 'text'>('page');
</script>

<Card>
  <div class="c-between">
    <div class="c-row"><strong class="mono c-wrap">{blob.path.split('/').pop()}</strong>
      <span class="muted c-small">{fmtBytes(blob.size, false, true)}{blob.binary || blob.tooLarge ? '' : ` · ${plural(lines.length, 'line')}`}</span></div>
    <div class="c-row">
      {#if md}<Segmented label="Show it as" bind:value={as} options={[{ value: 'page', label: 'Page' }, { value: 'text', label: 'Text' }]} />{/if}
      {#if mode.live}<Button size="sm" onclick={() => (location.href = rawUrl(repo, ref, blob.path))}>{#snippet icon()}<Download />{/snippet}Download</Button>{/if}
    </div>
  </div>
  {#if blob.binary}
    <p class="muted">This file isn't text, so it isn't shown. Download it to open it.</p>
  {:else if blob.tooLarge}
    <p class="muted">This file is over 1 MB, too large to show here. Download it to open it.</p>
  {:else if md && as === 'page'}
    <Markdown text={blob.text} folder={blob.path.split('/').slice(0, -1).join('/')} {href} />
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="code" tabindex="0" role="region" aria-label="The file's text"><pre class="n" aria-hidden="true">{numbers}</pre><pre class="t">{blob.text}</pre></div>
  {/if}
</Card>

<style>
  .code { display: flex; overflow-x: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); font-family: var(--font-mono); font-size: 0.834rem; line-height: 1.55; }
  pre { margin: 0; padding: 12px; }
  .n { color: var(--text-faint); text-align: right; user-select: none; border-right: 1px solid var(--border); flex: none; }
  .t { flex: 1; }
</style>
