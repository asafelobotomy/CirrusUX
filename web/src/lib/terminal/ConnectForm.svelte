<script lang="ts">
  // Who to log in as, and for a shell or for files.
  import Button from '../components/Button.svelte';
  import Segmented from '../components/Segmented.svelte';
  import { people } from '../access';
  import { live } from '../state/live.svelte';
  import { Clock, Play, ShieldCheck, TriangleAlert } from '../icons';
  import { openTab, terms, type Kind } from './sessions.svelte';
  let { kind = $bindable('ssh'), user = $bindable(''), asleep }: { kind?: Kind; user?: string; asleep: boolean } = $props();

  const accounts = $derived(people(live.access).filter((u) => !u.locked));
  $effect(() => {
    if (!user && accounts.length) user = accounts[0].name;
  });
  const running = $derived(terms.tabs.filter((t) => t.state !== 'ended').length);
  const why = $derived(asleep ? 'The server is asleep.' : running >= terms.max ? `${terms.max} are open. End one first.` : undefined);
  let busy = $state(false);
  let error = $state('');

  async function connect(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!user || why || busy) return;
    busy = true;
    error = '';
    try {
      await openTab(user, kind);
    } catch {
      error = "The terminal didn't load. Refresh the page and try again.";
    } finally {
      busy = false;
    }
  }
</script>

<form onsubmit={connect}>
  <div class="c-row">
    <Segmented label="Session" bind:value={kind} options={[{ value: 'ssh', label: 'Shell' }, { value: 'sftp', label: 'Files (sftp)' }]} />
    <label class="who"><span>as</span>
      {#if accounts.length}
        <select class="c-input" bind:value={user}>{#each accounts as a (a.name)}<option value={a.name}>{a.name}</option>{/each}</select>
      {:else}
        <input class="c-input mono" bind:value={user} placeholder="login name" autocomplete="username" autocapitalize="none" spellcheck="false" />
      {/if}
    </label>
    <Button variant="primary" type="submit" disabled={!user || busy || !!why} title={why}>{#snippet icon()}<Play />{/snippet}{busy ? 'Connecting…' : 'Connect'}</Button>
  </div>
  {#if error}<p class="c-bad c-small" role="alert">{error}</p>{/if}
  <p class="c-note"><span class="c-ok"><ShieldCheck size={15} /></span>Log in with the panel's key if the account allows it, or else its password and code.</p>
  <p class="c-note"><span class="c-warn"><TriangleAlert size={15} /></span>Commands run at once: nothing here is confirmed or can be undone.</p>
  <p class="c-note"><Clock />Check the server's host key on the first connection. A session goes on when you leave the page. It closes after 30 idle minutes, or 12 hours at most.</p>
</form>

<style>
  form { display: flex; flex-direction: column; gap: 14px; padding: 22px; }
  .who { display: flex; gap: 8px; align-items: center; color: var(--text-muted); }
  .who input { max-width: 180px; }
</style>
