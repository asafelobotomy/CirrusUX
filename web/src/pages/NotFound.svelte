<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Button from '../lib/components/Button.svelte';
  import { go } from '../lib/state/ui.svelte';
</script>

<PageHead title="Page not found" lede="The address may be old or mistyped.">
  {#snippet actions()}<Button variant="primary" onclick={() => go('home')}>Go home</Button>{/snippet}
</PageHead>
