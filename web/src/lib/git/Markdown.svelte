<script lang="ts">
  // Draws a README from markdown.ts. Every word is set as text, never as HTML.
  import { markdown, type Inline } from './markdown';
  let { text, folder = '', href }: { text: string; folder?: string; /** The address of a file in the repository. */ href: (path: string) => string } = $props();
  const blocks = $derived(markdown(text, folder));
</script>

{#snippet words(list: Inline[])}{#each list as w}{#if w.kind === 'code'}<code>{w.text}</code>{:else if w.kind === 'strong'}<strong>{w.text}</strong>{:else if w.kind === 'em'}<em>{w.text}</em>{:else if w.kind === 'link'}<a href={w.href} target="_blank" rel="noreferrer noopener">{w.text}</a>{:else if w.kind === 'file'}<a href={href(w.path)}>{w.text}</a>{:else}{w.text}{/if}{/each}{/snippet}

<div class="md">
  {#each blocks as b}
    {#if b.kind === 'heading'}<svelte:element this={b.level < 2 ? 'h2' : b.level === 2 ? 'h3' : 'h4'}>{@render words(b.text)}</svelte:element>
    {:else if b.kind === 'para'}<p>{@render words(b.text)}</p>
    {:else if b.kind === 'quote'}<blockquote>{@render words(b.text)}</blockquote>
    {:else if b.kind === 'code'}<pre class="c-pre">{b.text}</pre>
    {:else if b.kind === 'rule'}<hr />
    {:else if b.kind === 'list'}
      <ul>{#each b.items as i}<li style="--d: {i.depth}"><span class="mark" aria-hidden="true">{i.done === undefined ? i.mark : i.done ? '☑' : '☐'}</span><span>{@render words(i.text)}</span></li>{/each}</ul>
    {:else if b.kind === 'table'}
      <div class="c-scroll"><table class="c-table" style="--min-table: 0"><thead><tr>{#each b.head as h}<th>{@render words(h)}</th>{/each}</tr></thead><tbody>{#each b.rows as r}<tr>{#each r as c}<td>{@render words(c)}</td>{/each}</tr>{/each}</tbody></table></div>
    {/if}
  {/each}
</div>

<style>
  .md { display: flex; flex-direction: column; gap: 14px; line-height: 1.6; overflow-wrap: anywhere; max-width: 80ch; }
  h2 { font-size: 1.334rem; font-weight: 700; letter-spacing: -0.01em; } h3 { font-size: 1.134rem; font-weight: 600; margin-top: 6px; } h4 { font-size: 1rem; font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 5px; }
  li { display: flex; gap: 10px; padding-left: calc(var(--d) * 14px); } li > :last-child { min-width: 0; }
  .mark { flex: none; min-width: 1.1em; color: var(--text-faint); }
  blockquote { margin: 0; padding-left: 14px; border-left: 3px solid var(--border-strong); color: var(--text-muted); }
  hr { width: 100%; border: 0; border-top: 1px solid var(--border); margin: 4px 0; }
</style>
