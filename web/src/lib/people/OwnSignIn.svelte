<script lang="ts">
  // Your own way in: a password, codes from an app, and recovery codes.
  // Each is saved on its own, because the gateway has to check a code
  // before it counts.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeLine from '../components/CodeLine.svelte';
  import Badge from '../components/Badge.svelte';
  import MakeMine from './MakeMine.svelte';
  import OwnLogin from './OwnLogin.svelte';
  import Meter from '../components/Meter.svelte';
  import { mode } from '../api.svelte';
  import { toast } from '../state/ui.svelte';
  import { myPassword, mySignIn, newRecovery, signOutElsewhere, startCodes, turnOffCodes, turnOnCodes, type MySignIn } from './api';
  import { strength } from './people';
  import { Check, Download, Printer } from '../icons';

  // onmade: the owner's account was made, and the browser is about to leave for its sign-in.
  let { onready, onmade }: { onready?: (m: MySignIn) => void; onmade?: () => void } = $props();
  let my = $state<MySignIn | null>(null);
  let error = $state('');
  let busy = $state(false);

  let current = $state('');
  let next = $state('');
  let again = $state('');
  let setup = $state<{ secret: string; qr: string } | null>(null);
  let code = $state('');
  let proof = $state('');
  let codes = $state<string[]>([]);
  let saved = $state(false);
  let asking = $state<'' | 'off' | 'recovery'>('');
  const pw = $derived(strength(next));

  async function load(): Promise<void> {
    my = await mySignIn();
    onready?.(my);
  }
  $effect(() => { load().catch((e) => (error = (e as Error).message)); });

  async function run(what: () => Promise<unknown>, said?: string): Promise<boolean> {
    busy = true;
    error = '';
    try {
      await what();
      await load();
      if (said) toast(said, 'ok');
      return true;
    } catch (e) {
      error = (e as Error).message;
      return false;
    } finally {
      busy = false;
    }
  }

  async function savePassword(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (await run(() => myPassword(current, next), 'Password saved')) current = next = again = '';
  }
  async function saveCodes(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const got: string[] = [];
    if (await run(async () => got.push(...(await turnOnCodes(setup!.secret, code.replace(/\s/g, ''), proof)).codes))) {
      codes = got;
      setup = null;
      code = proof = '';
    }
  }
  async function prove(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const what = asking;
    const got: string[] = [];
    const ok = await run(async () => { if (what === 'off') await turnOffCodes(code); else got.push(...(await newRecovery(code)).codes); }, what === 'off' ? 'Codes are off' : 'New recovery codes made');
    if (!ok) return;
    codes = got;
    code = asking = '';
  }
  function download(): void {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([`CirrusUX recovery codes. Each works once.\n\n${codes.join('\n')}\n`], { type: 'text/plain' }));
    a.download = 'cirrusux-recovery-codes.txt';
    a.click();
    URL.revokeObjectURL(a.href);
  }
</script>

{#if error && !asking}<p class="err" role="alert">{error}</p>{/if}
{#if my && !my.account}
  {#if my.canMake && my.passwords}<MakeMine needsCode={my.needsCode} {onmade} />
  {:else}<Card title="You're using the home network password"><p class="muted">{my.canMake ? 'To create your own account, allow passwords in your sign-in rules.' : 'To change a password or codes, sign out, then sign in with your own account.'}</p></Card>{/if}
{:else if my && !my.passwords}
  <Card title="Nothing to set up here"><p class="muted">You sign in{my.tailscale ? ` as ${my.tailscale}` : ''} through the service in front of the panel. Passwords are only for the panel's home address, which is off.</p></Card>
{:else if my}
  <Card title="1. Password" subtitle={my.password ? 'Changing it signs out your other devices.' : 'For signing in when Tailscale isn’t there.'}>
    {#snippet actions()}{#if my?.password}<Badge tone="ok">{#snippet icon()}<Check size={12} />{/snippet}Set</Badge>{/if}{/snippet}
    <form class="c-stack" onsubmit={savePassword}>
      <div class="c-grid" style:--min="220px">
        {#if my.password}<label class="c-field">Current password<input class="c-input" type="password" bind:value={current} autocomplete="current-password" required /></label>{/if}
        <label class="c-field">New password<input class="c-input" type="password" bind:value={next} autocomplete="new-password" minlength="12" required /></label>
        <label class="c-field">Repeat password<input class="c-input" type="password" bind:value={again} autocomplete="new-password" required />{#if again && again !== next}<small class="c-warn">Passwords don't match.</small>{/if}</label>
      </div>
      <div class="c-between">
        <div class="strong" aria-live="polite">{#if next}<div class="bar"><Meter value={pw.score} max={3} tone={pw.score === 3 ? 'ok' : pw.score === 2 ? 'accent' : 'warn'} label="Strength" /></div><span class="c-small"><b>{pw.word}</b> {[...next].length} characters.</span>{:else}<span class="c-small muted">At least 12 characters. Longer is stronger.</span>{/if}</div>
        <Button variant={my.password ? 'secondary' : 'primary'} type="submit" disabled={busy || pw.score < 2 || next !== again}>Save password</Button>
      </div>
    </form>
  </Card>

  <Card title="2. Two-step codes" subtitle={my.twoStep ? 'You enter a code from your app after your password.' : my.needsCode ? 'Required by your sign-in rules.' : 'A 6-digit code from an app, after your password.'}>
    {#snippet actions()}{#if my?.twoStep}<Badge tone="ok">{#snippet icon()}<Check size={12} />{/snippet}On</Badge>{/if}{/snippet}
    {#if my.twoStep}
      {#if asking === 'off'}{@render ask('Turn off codes', 'A code from the app, or a recovery code')}
      {:else}<div><Button onclick={() => { asking = 'off'; code = error = ''; }} disabled={my.needsCode} title={my.needsCode ? 'Your sign-in rules ask for a code' : undefined}>Turn off codes…</Button></div>{/if}
    {:else if setup}
      <form class="setup" onsubmit={saveCodes}>
        <img src="data:image/svg+xml;base64,{btoa(setup.qr)}" alt="QR code for your authenticator app" width="168" height="168" />
        <div class="c-stack c-grow">
          <p class="muted">Scan this with any authenticator app, then type the code it shows.</p>
          <div class="c-field">Can't scan? Type this key instead.<CodeLine text={setup.secret.replace(/(.{4})(?=.)/g, '$1 ')} label="Copy key" wrap /></div>
          <div class="c-row">
            <label class="c-field">6-digit code<input class="c-input mono code" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="7" required /></label>
            {#if my.password}<label class="c-field">Your password<input class="c-input" type="password" bind:value={proof} autocomplete="current-password" required /></label>{/if}
          </div>
          <div class="c-end"><Button variant="primary" type="submit" disabled={busy || code.replace(/\s/g, '').length !== 6}>Turn on codes</Button><Button variant="ghost" onclick={() => (setup = null)}>Not now</Button></div>
        </div>
      </form>
    {:else}
      <div><Button variant={my.password ? 'primary' : 'secondary'} disabled={busy} onclick={() => run(async () => (setup = await startCodes()))}>Set up codes</Button></div>
    {/if}
  </Card>

  {#if my.twoStep}
    <Card title="3. Recovery codes" subtitle={codes.length ? "For when you lose your phone. Each works once. Save them somewhere else now: they aren't shown again." : `${my.recoveryLeft} of 8 left. For when you lose your phone.`}>
      {#snippet actions()}{#if codes.length}<Button size="sm" onclick={download}>{#snippet icon()}<Download />{/snippet}Download</Button><Button size="sm" onclick={() => print()}>{#snippet icon()}<Printer />{/snippet}Print</Button>{/if}{/snippet}
      {#if codes.length}
        <ul class="codes">{#each codes as c}<li><code>{c}</code></li>{/each}</ul>
        <label class="saved"><input type="checkbox" bind:checked={saved} onchange={() => { if (saved) { codes = []; saved = false; } }} /> I saved these codes</label>
      {:else if asking === 'recovery'}{@render ask('Make new codes', 'A code from the app. The old recovery codes stop working')}
      {:else}<div><Button onclick={() => { asking = 'recovery'; code = error = ''; }}>New codes…</Button></div>{/if}
    </Card>
  {/if}

  {#if mode.local && mode.onePerson}<OwnLogin login={my.tailscale} onsaved={load} />{/if}
  {#if my.password}
    <Card title="Other devices" subtitle="Ends every password sign-in except this one.">
      {#snippet actions()}<Button disabled={busy} onclick={() => run(signOutElsewhere, 'Signed out everywhere else')}>Sign out others</Button>{/snippet}
    </Card>
  {/if}
{:else if !error}<p class="muted">Loading…</p>{/if}

{#snippet ask(label: string, hint: string)}
  <form class="c-row" onsubmit={prove}>
    <label class="c-field">{hint}<input class="c-input mono" bind:value={code} autocomplete="one-time-code" maxlength="20" required aria-invalid={!!error} />{#if error}<small class="c-bad" role="alert">{error}</small>{/if}</label>
    <Button type="submit" disabled={busy || !code}>{label}</Button><Button variant="ghost" onclick={() => { asking = error = ''; }}>Cancel</Button>
  </form>
{/snippet}

<style>
  .err { padding: 11px 14px; border: 1px solid color-mix(in oklab, var(--bad) 45%, var(--border)); border-radius: 12px; background: var(--bad-soft); }
  .strong { display: flex; align-items: center; gap: 12px; flex: 1 1 260px; }
  .bar { width: 140px; }
  .setup { display: flex; gap: 24px; flex-wrap: wrap; align-items: flex-start; }
  .setup img { border-radius: 12px; }
  .setup .c-grow { flex-basis: 280px; }
  .setup .c-row { align-items: flex-end; }
  .code { width: 150px; letter-spacing: 0.2em; font-size: 1.1rem; }
  .c-row { align-items: flex-end; }
  .codes { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 8px; }
  .codes li { padding: 10px; text-align: center; border: 1px solid var(--border); border-radius: 10px; background: var(--surface-2); }
  .saved { display: flex; align-items: center; gap: 10px; font-weight: 600; font-size: 0.934rem; }
  .saved input { width: 17px; height: 17px; accent-color: var(--accent); }
</style>
