<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Button from '../lib/components/Button.svelte';
  import { go } from '../lib/state/ui.svelte';
</script>

<PageHead title="There is no page here" lede="The address may be from an older version of the panel, or mistyped.">
  {#snippet actions()}<Button variant="primary" onclick={() => go('home')}>Go home</Button>{/snippet}
</PageHead>
