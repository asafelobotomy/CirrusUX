<script lang="ts">
  import Everyone from '../lib/people/Everyone.svelte';
  import OnePerson from '../lib/people/OnePerson.svelte';
  import { mode } from '../lib/api.svelte';
</script>

{#if mode.onePerson}<OnePerson />{:else}<Everyone />{/if}
