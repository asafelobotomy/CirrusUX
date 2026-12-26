<script lang="ts">
  // A step's question, and one line about it.
  let { title, lede }: { title: string; lede: string } = $props();
</script>

<header>
  <h1 tabindex="-1">{title}</h1>
  <p>{lede}</p>
</header>

<style>
  header { display: flex; flex-direction: column; gap: 10px; }
  h1 { font-size: 2rem; font-weight: 700; letter-spacing: -0.02em; line-height: 1.15; text-wrap: balance; overflow-wrap: anywhere; }
  h1:focus { outline: none; }
  p { color: var(--text-muted); font-size: 1.034rem; line-height: 1.5; max-width: 62ch; text-wrap: pretty; }
  @media (max-width: 639px) { h1 { font-size: 1.7rem; } }
</style>
