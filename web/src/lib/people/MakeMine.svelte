<script lang="ts">
  // The owner's own account, on a panel that has only the home network password.
  // The gateway then leads through setting up codes, and signs in with it.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { makeMine } from './api';
  import { idFrom, idProblem, strength } from './people';
  let name = $state('');
  let typed = $state<string | null>(null);
  let password = $state('');
  let again = $state('');
  let tailscale = $state('');
  let busy = $state(false);
  let error = $state('');
  const id = $derived(typed ?? idFrom(name));
  const pw = $derived(strength(password));
  const missing = $derived(idProblem(id, []) || (pw.score < 2 ? 'Choose a longer password' : again !== password ? 'Type the password again' : ''));

  async function make(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (missing || busy) return;
    busy = true;
    error = '';
    try {
      location.assign((await makeMine({ id, name, password, tailscale })).next);
    } catch (x) {
      error = (x as Error).message;
      busy = false;
    }
  }
</script>

<Card title="Make a sign-in of your own" subtitle="You're using the home network password, which has no codes. It is switched off once you have signed in with your own account.">
  <form class="c-stack" onsubmit={make}>
    <div class="c-grid" style:--min="220px">
      <label class="c-field">Your name<input class="c-input" bind:value={name} maxlength="80" autocomplete="name" /></label>
      <label class="c-field">Sign-in name<input class="c-input mono" bind:value={() => id, (v) => (typed = v)} autocomplete="username" autocapitalize="none" spellcheck="false" required /><small>Lower-case letters and digits. Can't be changed later.</small></label>
      <label class="c-field">Password<input class="c-input" type="password" bind:value={password} autocomplete="new-password" minlength="12" required /><small>At least 12 characters.{password ? ` ${pw.word}` : ''}</small></label>
      <label class="c-field">Again<input class="c-input" type="password" bind:value={again} autocomplete="new-password" required /></label>
      <label class="c-field">Tailscale login, if you have one<input class="c-input mono" bind:value={tailscale} autocapitalize="none" autocomplete="off" spellcheck="false" placeholder="you@example.com" /><small>Then Tailscale opens the panel for you too. You can add it later.</small></label>
    </div>
    {#if error}<p class="c-bad" role="alert">{error}</p>{/if}
    <div class="c-end">{#if missing && (name || typed)}<span class="c-small muted">{missing}</span>{/if}<Button variant="primary" type="submit" disabled={!!missing || busy}>Make it and sign in</Button></div>
  </form>
</Card>
