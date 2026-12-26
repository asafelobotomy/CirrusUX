<script lang="ts">
  // A key for an app that can't open the sign-in page itself.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import { makeKey, type May } from '../state/connect.svelte';

  let { open = $bindable(false) }: { open?: boolean } = $props();
  let name = $state('');
  let may = $state<May>('look');
  let days = $state(90);
  let secret = $state('');
  let problem = $state('');

  $effect(() => {
    if (!open) secret = problem = '';
  });

  async function make(e: SubmitEvent) {
    e.preventDefault();
    try {
      problem = '';
      secret = await makeKey(name.trim(), may, days);
      name = '';
    } catch (err) {
      problem = (err as Error).message;
    }
  }
</script>

<Dialog bind:open label="Make a key for an app">
  {#if secret}
    <div class="c-stack">
      <h2>The app's key</h2>
      <p class="muted">Give it to the app as its bearer token. It won't be shown again, and whoever has it can do what the app may.</p>
      <CodeLine text={secret} label="Copy the key" wrap />
      <div class="end"><Button variant="primary" onclick={() => (open = false)}>Done</Button></div>
    </div>
  {:else}
    <form class="c-stack" onsubmit={make}>
      <h2>Make a key for an app</h2>
      <label class="c-field">Which app it's for<input class="c-input" bind:value={name} placeholder="Laptop" maxlength="60" /></label>
      <div class="c-grid" style="--min: 150px">
        <label class="c-field">It may<select class="c-input" bind:value={may}><option value="look">Only look</option><option value="full">Do anything</option></select></label>
        <label class="c-field">It lasts<select class="c-input" bind:value={days}>
          <option value={30}>30 days</option><option value={90}>90 days</option><option value={365}>A year</option><option value={0}>Until you disconnect it</option>
        </select></label>
      </div>
      {#if problem}<p class="c-warn" role="alert">{problem}</p>{/if}
      <div class="end"><Button type="button" onclick={() => (open = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!name.trim()}>Make the key</Button></div>
    </form>
  {/if}
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
  .c-field select { width: 100%; }
</style>
