<script lang="ts">
  // Encrypted copies of Proton Pass: off until the owner signs in through the
  // wizard, or pastes a token of their own, which leaves the page as it is sent.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import { mode } from '../api.svelte';
  import { live, needsAgent } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { fmtAgo } from '../time.svelte';
  import { confirmPasswordsNow, confirmPasswordsOff, confirmPasswordsSet } from './passwords';
  import PasswordsWizard from './PasswordsWizard.svelte';
  import { countLine, tokenProblem } from './passwordsWire';

  const p = $derived(live.passwords);
  const newer = $derived(needsAgent('passwords_signin')); // an older agent takes only a token
  const why = $derived(needsAgent('passwords_set') ?? (power.state === 'awake' ? undefined : `Wake ${mode.server} first`));
  let wizard = $state(false);
  let editing = $state(false);
  let token = $state('');
  let tried = $state(false);
  const problem = $derived(tokenProblem(token));

  const setUp = () => (newer ? open() : (wizard = true));
  function open() { token = ''; tried = false; editing = true; }
  function close() { token = ''; editing = false; }
  function save() {
    tried = true;
    if (!problem && !why) confirmPasswordsSet(token.trim(), close);
  }
</script>

<Card title="Password manager" subtitle={p?.on ? 'Proton Pass is copied here before each backup.' : 'Keep an encrypted copy of Proton Pass on this server.'}
  info="For the day you lose your Proton account. It only reads: nothing in Proton Pass changes. The system backup takes the copies along, so they reach your second place too.">
  {#if p?.on && !editing}
    <div class="c-row">
      <div class="c-item">
        <span>{p.running ? 'Copying now' : !p.last ? 'Not copied yet' : p.last.ok ? `Last copied ${fmtAgo(p.last.end)}` : `The last copy failed ${fmtAgo(p.last.end)}`}</span>
        {#if p.last?.ok}<span>{countLine(p.last)}. {p.copies} {p.copies === 1 ? 'copy' : 'copies'} kept.</span>
        {:else if p.last?.error}<span class="bad c-wrap">{p.last.error}</span>{/if}
        {#if p.last && !p.last.ok}<span>{p.good ? `The last good copy is from ${fmtAgo(p.good.end)}.` : 'There is no good copy yet.'}</span>{/if}
        {#if p.last?.before}<span class="bad">The copy before had {p.last.before} items. The copy from before is kept.</span>
        {:else if p.last?.shrunk}<span class="bad">{p.last.shrunk === 1 ? 'One vault has' : `${p.last.shrunk} vaults have`} far fewer items than before. Look in Proton Pass. The copy from before is kept.</span>{/if}
        {#if p.last?.missing}<span class="bad c-wrap">Missing from it: {p.last.missing}</span>{/if}
      </div>
      <Button disabled={!!why || p.running} title={why} onclick={confirmPasswordsNow}>Copy now…</Button>
      <Button variant="ghost" disabled={!!why} title={why} onclick={setUp}>Change…</Button>
      <Button variant="ghost" disabled={!!why} title={why} onclick={confirmPasswordsOff}>Stop…</Button>
    </div>
    <p class="muted c-small">A vault you add later isn't copied until you press Change and tick it too.</p>
  {:else if editing}
    <form onsubmit={(e) => { e.preventDefault(); save(); }}>
      <p>Make a token that can only read, on a computer where Proton's <code>pass-cli</code> is signed in. Repeat the second line for each vault.</p>
      <CodeLine text="pass-cli pat create --name cirrusux --expiration 1y" label="Copy command" wrap />
      <CodeLine text={'pass-cli pat access grant --personal-access-token-name cirrusux --role viewer --vault-name "Personal"'} label="Copy command" wrap />
      <label class="c-field">Access token
        <input class="c-input mono" type="password" bind:value={token} autocomplete="off" spellcheck="false" /></label>
      {#if tried && problem}<p class="bad c-small" role="alert">{problem}</p>{/if}
      <p class="muted c-small">Copies open only with your backup key. Keep that key outside Proton Pass too: if it is only in there, you lose both at once.</p>
      <div class="c-row"><Button type="submit" variant="primary" disabled={!!why} title={why}>Save…</Button><Button variant="ghost" onclick={close}>Cancel</Button></div>
    </form>
  {:else}
    {#if p?.copies}<p class="muted">{p.copies} {p.copies === 1 ? 'copy' : 'copies'} from before {p.copies === 1 ? 'is' : 'are'} kept.</p>{/if}
    <div><Button disabled={!!why} title={why} onclick={setUp}>Set up…</Button></div>
  {/if}
</Card>

{#if wizard}<PasswordsWizard bind:open={wizard} token={open} />{/if}

<style>
  form { display: flex; flex-direction: column; gap: 12px; }
  p { margin: 0; }
  .bad { color: var(--bad); }
</style>
