<script lang="ts">
  // Text with its #12 and TICKET-12 words made into links.
  import { linkify, type LinkRule } from './links';
  let { text, repo, rules = [] }: { text: string; repo: string; rules?: LinkRule[] } = $props();
</script>

{#each linkify(text, repo, rules) as p, i (i)}{#if p.href}<a class="c-link" href={p.href} target={p.outside ? '_blank' : undefined} rel={p.outside ? 'noopener noreferrer' : undefined}>{p.text}</a>{:else}{p.text}{/if}{/each}
