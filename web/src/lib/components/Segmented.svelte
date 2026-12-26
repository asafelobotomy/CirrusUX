<script lang="ts" generics="T extends string | number">
  let { value = $bindable(), options, label }: { value: T; options: { value: T; label: string }[]; label: string } = $props();
</script>

<div class="seg" role="radiogroup" aria-label={label}>
  {#each options as o (o.value)}
    <button
      type="button" role="radio" aria-checked={value === o.value}
      class:on={value === o.value} onclick={() => (value = o.value)}
    >{o.label}</button>
  {/each}
</div>

<style>
  .seg {
    display: inline-flex; flex-wrap: wrap; padding: 3px; gap: 2px; border-radius: calc(var(--radius-sm) + 1px);
    background: var(--bg); border: 1px solid var(--border);
  }
  button {
    border: 1px solid transparent; background: transparent; color: var(--text-muted);
    min-height: 32px; padding: 0 12px; border-radius: calc(var(--radius-sm) - 2px);
    font-size: 0.867rem; font-weight: 600;
    transition: background var(--dur-1) var(--ease), color var(--dur-1) var(--ease);
  }
  button:hover { color: var(--text); }
  .on { background: var(--surface-3); color: var(--text); border-color: var(--border-strong); }
</style>
