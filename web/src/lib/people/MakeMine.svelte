<script lang="ts">
  // The owner's own account, on a panel that has only the home network password.
  // The gateway then leads through setting up codes, and signs in with it.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { makeMine } from './api';
  import { idFrom, idProblem, strength } from './people';
  // needsCode: the rules ask for a code, so setting one up comes next and can't be skipped.
  let { needsCode = false, onmade }: { needsCode?: boolean; onmade?: () => void } = $props();
  let name = $state('');
  let typed = $state<string | null>(null);
  let password = $state('');
  let again = $state('');
  let tailscale = $state('');
  let busy = $state(false);
  let error = $state('');
  const id = $derived(typed ?? idFrom(name));
  const pw = $derived(strength(password));
  const idBad = $derived(idProblem(id, []));
  const differ = $derived(!!again && again !== password);
  const missing = $derived(idBad || (!id ? 'Choose a sign-in name' : pw.score < 2 ? 'Use a longer password' : again !== password ? 'Type the password again' : ''));

  async function make(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (missing || busy) return;
    busy = true;
    error = '';
    try {
      const { next } = await makeMine({ id, name, password, tailscale });
      onmade?.();
      location.assign(next);
    } catch (x) {
      error = (x as Error).message;
      busy = false;
    }
  }
</script>

<Card title="Create your account" subtitle="It replaces the home network password, which is switched off once you sign in.">
  <form class="c-stack" onsubmit={make}>
    <div class="c-grid" style:--min="220px">
      <label class="c-field">Your name<input class="c-input" bind:value={name} maxlength="80" autocomplete="name" /></label>
      <label class="c-field">Sign-in name<input class="c-input mono" bind:value={() => id, (v) => (typed = v)} autocomplete="username" autocapitalize="none" spellcheck="false" required aria-invalid={!!idBad} />{#if idBad}<small class="c-bad" role="alert">{idBad}</small>{:else}<small>Lower-case letters, digits and dashes. Can't be changed.</small>{/if}</label>
      <label class="c-field">Password<input class="c-input" type="password" bind:value={password} autocomplete="new-password" minlength="12" required /><small>At least 12 characters.{password ? ` ${pw.word}` : ''}</small></label>
      <label class="c-field">Repeat password<input class="c-input" type="password" bind:value={again} autocomplete="new-password" required aria-invalid={differ} />{#if differ}<small class="c-warn" role="alert">Passwords don't match.</small>{/if}</label>
      <label class="c-field">Tailscale login (optional)<input class="c-input mono" bind:value={tailscale} autocapitalize="none" autocomplete="off" spellcheck="false" placeholder="you@example.com" /><small>Lets you sign in with Tailscale too.</small></label>
    </div>
    {#if needsCode}<p class="c-small muted">Next you set up sign-in codes. Have an authenticator app ready on your phone: Aegis, 2FAS, Google Authenticator, or a password manager that makes codes.</p>{/if}
    {#if error}<p class="c-bad" role="alert">{error}</p>{/if}
    <div class="c-end">{#if missing && !idBad && !differ && (name || typed)}<span class="c-small muted">{missing}</span>{/if}<Button variant="primary" type="submit" disabled={!!missing || busy}>Create and sign in</Button></div>
  </form>
</Card>
