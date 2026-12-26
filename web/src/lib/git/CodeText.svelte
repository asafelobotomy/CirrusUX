<script lang="ts">
  // A message, with the error code in it linked to what it means.
  import { codeHref, splitCode } from './codes';

  let { text }: { text: string } = $props();
  const t = $derived(splitCode(text));
</script>

{t.before}{#if t.code}<a href={codeHref(t.code)} title="What {t.code} means">{t.code}</a>{/if}{t.after}

<style>
  a { color: inherit; white-space: nowrap; text-decoration: underline; text-underline-offset: 2px; }
</style>
