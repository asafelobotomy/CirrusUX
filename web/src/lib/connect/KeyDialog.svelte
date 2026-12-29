<script lang="ts">
  // A key for an app, or for the command line tool, that can't open the
  // sign-in page itself.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import type { May } from '../state/connect.svelte';

  interface Props {
    open?: boolean;
    label: string;
    nameLabel: string;
    /** Where the key goes. */
    use: string;
    /** What a view only key gets, in a sentence. */
    lookAbout?: string;
    makeKey: (name: string, may: May, days: number) => Promise<string>;
  }
  let { open = $bindable(false), label, nameLabel, use, lookAbout = '', makeKey }: Props = $props();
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

<Dialog bind:open {label}>
  {#if secret}
    <div class="c-stack">
      <h2>Your key</h2>
      <p class="muted">Copy it now: it won't be shown again. {use} Anyone who has it gets the same access.</p>
      <CodeLine text={secret} label="Copy key" wrap />
      <div class="end"><Button variant="primary" onclick={() => (open = false)}>Done</Button></div>
    </div>
  {:else}
    <form class="c-stack" onsubmit={make}>
      <h2>{label}</h2>
      <label class="c-field">{nameLabel}<input class="c-input" bind:value={name} placeholder="Laptop" maxlength="60" /></label>
      <div class="c-grid" style="--min: 150px">
        <label class="c-field">Access<select class="c-input" bind:value={may}><option value="look">View only</option><option value="full">Full access</option></select></label>
        <label class="c-field">Expires after<select class="c-input" bind:value={days}>
          <option value={30}>30 days</option><option value={90}>90 days</option><option value={365}>A year</option><option value={0}>Never</option>
        </select></label>
      </div>
      {#if lookAbout}<p class="muted"><b>View only:</b> {lookAbout}</p>{/if}
      {#if problem}<p class="c-warn" role="alert">{problem}</p>{/if}
      <div class="end"><Button type="button" onclick={() => (open = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!name.trim()}>Create key</Button></div>
    </form>
  {/if}
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
  .c-field select { width: 100%; }
</style>
