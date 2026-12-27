<script lang="ts">
  // Setting up the copies of Proton Pass without a terminal: check the backup
  // key, sign in on Proton's own page, choose the vaults. The server makes
  // its token itself. Closing this before the end signs the server out.
  import { onMount } from 'svelte';
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import { CircleCheck, ExternalLink, Loader, TriangleAlert } from '../icons';
  import { mode } from '../api.svelte';
  import { live } from '../state/live.svelte';
  import { checkKey, type KeyCheck } from './ageKey';
  import { cancel, choose, demoSignedIn, resume, signin, start, stop } from './signin.svelte';

  let { open = $bindable(false), token }: { open?: boolean; /** Paste a token instead. */ token: () => void } = $props();

  const STEPS = ['Backup key', 'Sign in', 'Vaults', 'Done'];
  const p = $derived(signin.p);
  let keyed = $state(false);
  const at = $derived(p.step === 'done' ? 3 : p.step === 'choose' || p.step === 'saving' ? 2 : keyed || p.step ? 1 : 0);

  let key = $state('');
  let checked = $state<KeyCheck | ''>('');
  let extra = $state('');
  let hasExtra = $state(false);
  let picked = $state<Record<number, boolean>>({});
  const places = $derived((p.vaults ?? []).map((_, i) => i).filter((i) => picked[i]));
  // Changing starts from what is copied now, so nothing drops out unnoticed.
  const again = !!live.passwords?.on;
  let started = false;
  $effect(() => {
    if (p.step !== 'choose' || started) return;
    started = true;
    picked = Object.fromEntries((p.copied ?? []).map((i) => [i, true]));
  });
  let sending = $state(false);
  let heading = $state<HTMLElement>();

  const KEY_SAYS: Record<KeyCheck, string> = {
    right: '',
    other: "This key doesn't open the backups here. Look for the one made when CirrusUX was installed.",
    broken: "This isn't a whole key. It starts with AGE-SECRET-KEY-1.",
    cannot: "This browser can't check a key. Make sure yourself that you have it, then press Check later.",
  };

  onMount(() => {
    signin.p = { step: '' };
    void resume();
    return () => { key = extra = ''; if (p.step === 'done' || p.step === 'failed') { stop(); signin.p = { step: '' }; } else cancel(); };
  });
  // Each step starts at its heading, for the keyboard and screen readers.
  $effect(() => { void at; heading?.focus(); });

  async function check() {
    checked = mode.live ? await checkKey(key, live.passwords?.keys ?? []) : 'right';
    if (checked === 'right') { key = ''; keyed = true; }
  }
  function go() { const e = hasExtra ? extra : ''; extra = ''; void start(e); }
  async function save() { sending = true; await choose(places); sending = false; }
  function paste() { open = false; token(); }
</script>

<Dialog bind:open label="Set up copies of Proton Pass" wide>
  <div class="c-stack">
    <ol>{#each STEPS as s, i (s)}<li class:on={i === at} class:past={i < at} aria-current={i === at ? 'step' : undefined}>{s}</li>{/each}</ol>

    {#if p.step === 'failed'}
      <h2 tabindex="-1" bind:this={heading}>That didn't work</h2>
      <p class="bad c-wrap" role="alert">{p.error}</p>
      {#if p.note}<p class="c-wrap">{p.note}</p>{/if}
      <p class="muted">Nothing was changed on {mode.server}.</p>
      <div class="end"><Button onclick={() => (open = false)}>Close</Button><Button variant="primary" onclick={() => { keyed = true; started = false; signin.p = { step: '' }; }}>Try again</Button></div>
    {:else if at === 0}
      <h2 tabindex="-1" bind:this={heading}>Check your backup key</h2>
      <p>Copies open only with the backup key you were given when CirrusUX was installed. Keep it outside Proton Pass too: if it is only in there, you lose both at once.</p>
      <form onsubmit={(e) => { e.preventDefault(); void check(); }}>
        <label class="c-field">Your backup key
          <input class="c-input mono" type="password" bind:value={key} oninput={() => (checked = '')} placeholder="AGE-SECRET-KEY-…" autocomplete="off" spellcheck="false" /></label>
        {#if checked && checked !== 'right'}<p class="bad c-small" role="alert">{KEY_SAYS[checked]}</p>{/if}
        <p class="muted c-small">Checked in this browser. It isn't sent or saved.</p>
        <div class="end"><Button variant="ghost" onclick={() => { key = ''; keyed = true; }}>Check later</Button><Button type="submit" variant="primary" disabled={!key.trim()}>Check key</Button></div>
      </form>
    {:else if at === 1 && !p.step}
      <h2 tabindex="-1" bind:this={heading}>Sign in to Proton</h2>
      <p>You sign in on Proton's own page. CirrusUX never sees your Proton password.</p>
      <p>Until you have chosen your vaults, {mode.server} is signed in to all of Proton Pass. Then it makes a token that can only read those vaults, and signs out. Someone who takes over {mode.server} could use that token to read them too.</p>
      <form onsubmit={(e) => { e.preventDefault(); go(); }}>
        <label class="check"><input type="checkbox" bind:checked={hasExtra} />My Proton Pass has an extra password</label>
        {#if hasExtra}
          <label class="c-field">Extra password<input class="c-input" type="password" bind:value={extra} autocomplete="off" /></label>
          <p class="muted c-small">Not your Proton password. {mode.server} uses it once, in memory, and doesn't save it.</p>
        {/if}
        <p class="muted c-small">{mode.server} downloads Proton's own tool from proton.me for this.</p>
        <div class="end"><Button variant="ghost" onclick={paste}>Paste a token instead…</Button><Button type="submit" variant="primary" disabled={hasExtra && !extra}>Start sign-in</Button></div>
      </form>
    {:else if at === 1}
      <h2 tabindex="-1" bind:this={heading}>Sign in to Proton</h2>
      {#if p.step === 'open' && p.url}
        <p>Sign in on the page that opens, then come back here. This goes on by itself.</p>
        <div><a class="go" href={p.url} target="_blank" rel="noopener noreferrer" onclick={demoSignedIn}><ExternalLink size={16} />Open Proton's sign-in page</a></div>
        <p class="wait" role="status"><Loader size={16} />Waiting for you to sign in. The link works for 10 minutes.</p>
      {:else}
        <p class="wait" role="status"><Loader size={16} />Getting Proton's tool ready. This can take a minute.</p>
      {/if}
      <div class="end"><Button onclick={() => (open = false)}>Cancel</Button></div>
    {:else if p.step === 'choose'}
      <h2 tabindex="-1" bind:this={heading}>Choose the vaults to copy</h2>
      <form onsubmit={(e) => { e.preventDefault(); void save(); }}>
        <fieldset disabled={sending}><legend class="muted c-small">{mode.server} can read only the ones you choose.{again ? " A vault you don't tick is no longer copied. The copies already made stay." : ''}</legend>
          {#each p.vaults ?? [] as v, i (i)}<label class="check"><input type="checkbox" bind:checked={picked[i]} /><span class="c-wrap">{v}{#if p.copied?.includes(i)}<span class="c-small {picked[i] ? 'muted' : 'bad'}"> {picked[i] ? 'Copied now' : 'Will no longer be copied'}</span>{/if}</span></label>{/each}
        </fieldset>
        {#if p.error}<p class="bad c-small" role="alert">{p.error}</p>{/if}
        <p class="muted c-small">The first copy starts right after this.</p>
        <div class="end"><Button onclick={() => (open = false)}>Cancel</Button><Button type="submit" variant="primary" disabled={!places.length || sending}>{places.length ? `Copy ${places.length} ${places.length === 1 ? 'vault' : 'vaults'}` : 'Copy'}</Button></div>
      </form>
    {:else if p.step === 'saving'}
      <h2 tabindex="-1" bind:this={heading}>Finishing</h2>
      <p class="wait" role="status"><Loader size={16} />Making the token and signing out of Proton.</p>
    {:else}
      <h2 tabindex="-1" bind:this={heading} class="ok"><CircleCheck size={22} />Proton Pass is set up</h2>
      <p>{mode.server} is making the first copy, and makes another before each backup. The Backups page shows how it went.</p>
      {#if p.note}<p class="note c-wrap"><TriangleAlert size={16} /><span>{p.note}</span></p>{/if}
      <p class="muted">The access ends after a year. You get a notice then, and sign in again here.</p>
      <div class="end"><Button variant="primary" onclick={() => (open = false)}>Done</Button></div>
    {/if}
    {#if signin.lost && p.step !== 'done' && p.step !== 'failed'}<p class="bad c-small" role="alert">No answer from {mode.server}. Still trying.</p>{/if}
  </div>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; outline: none; }
  p { margin: 0; line-height: 1.5; }
  form, fieldset { display: flex; flex-direction: column; gap: 12px; }
  fieldset { border: 0; padding: 0; margin: 0; max-height: 40vh; overflow-y: auto; }
  legend { padding: 0 0 10px; }
  ol { display: flex; flex-wrap: wrap; gap: 6px 18px; margin: 0; padding: 0; list-style: none; counter-reset: s; font-size: 0.867rem; color: var(--text-faint); }
  li { counter-increment: s; }
  li::before { content: counter(s) '. '; }
  li.past { color: var(--text-muted); }
  li.on { color: var(--text); font-weight: 600; }
  .check { display: flex; gap: 10px; align-items: center; }
  .end { display: flex; gap: 10px; justify-content: flex-end; flex-wrap: wrap; }
  .wait, .note, .ok { display: flex; gap: 10px; align-items: center; }
  .wait { color: var(--text-muted); }
  .wait :global(svg) { animation: spin 1.1s linear infinite; }
  .ok :global(svg) { color: var(--ok); }
  .note :global(svg) { color: var(--warn); flex: none; }
  .bad { color: var(--bad); }
  .go { display: inline-flex; align-items: center; gap: 8px; min-height: 42px; padding: 0 18px; border-radius: var(--radius-sm); background: var(--accent); color: var(--on-accent); font-weight: 600; text-decoration: none; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .wait :global(svg) { animation: none; } }
</style>
