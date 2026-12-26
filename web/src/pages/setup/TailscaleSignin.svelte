<script lang="ts">
  // Signing the panel's machine in to Tailscale without the terminal: the
  // server asks Tailscale for a link, and a person opens it.
  import Note from './Note.svelte';
  import Card from '../../lib/components/Card.svelte';
  import Button from '../../lib/components/Button.svelte';
  import CodeLine from '../../lib/components/CodeLine.svelte';
  import { mode } from '../../lib/api.svelte';
  import { followSignin, startSignin, wizard } from '../../lib/setup/wizard.svelte';
  import { Check, ExternalLink, Loader } from '../../lib/icons';

  let { onskip }: { onskip: () => void } = $props();
  const v = $derived(wizard.view!);
  const t = $derived(v.tailscale);
  const where = $derived(mode.setup === 'split' ? mode.gateway : mode.server);
  const at = $derived(t.state === 'done' ? 3 : t.state === 'waiting' ? 1 : 0);

  $effect(() => followSignin());

  let asking = $state(false);
  async function ask() {
    asking = true;
    await startSignin();
    asking = false;
  }
  const STEPS = $derived([
    { title: 'Open the link', text: 'Here, or scan the code with your phone.' },
    { title: 'Sign in or sign up', text: 'Free for personal use. CirrusUX never sees your password.' },
    { title: 'Come back here', text: 'This page updates by itself.' },
  ]);
  const AFTER = [
    'The panel gets an address on your tailnet.',
    'Each device you use away from home needs the Tailscale app too.',
    'Your password still works.',
  ];
</script>

<Note title="{where} isn't signed in to Tailscale" tone="warn">
  <span>For now, the panel only works at home.</span>
</Note>

<Card title="Sign in to Tailscale" subtitle="Takes about a minute. This happens right away.">
  {#if !t.can}
    <Note title="Allow this in the terminal first" tone="warn">
      <span>Run this on {where}, then come back:</span>
      <div class="cmd"><CodeLine text={v.reopen} label="Copy command" /></div>
    </Note>
  {:else}
    <div class="two">
      <ol>
        {#each STEPS as s, i (s.title)}
          <li class:now={i === at} class:past={i < at}>
            <span class="mark" aria-hidden="true">{#if i < at}<Check size={14} strokeWidth={2.5} />{:else}{i + 1}{/if}</span>
            <div>
              <strong>{s.title}</strong><span class="muted c-small">{s.text}</span>
              {#if i === 0}
                {#if t.link}
                  <div class="c-row"><a class="go" href={t.link} target="_blank" rel="noopener noreferrer"><ExternalLink size={16} />Sign in with Tailscale</a></div>
                  <CodeLine text={t.link} label="Copy link" />
                {:else if t.state !== 'done'}
                  <div><Button variant="primary" disabled={asking || t.state === 'starting'} onclick={() => void ask()}>{t.state === 'starting' || asking ? 'Asking for a link…' : t.state === 'failed' ? 'Ask for a new link' : 'Get a sign-in link'}</Button></div>
                {/if}
              {/if}
            </div>
          </li>
        {/each}
      </ol>
      {#if t.qr && t.link}
        <figure><img src="data:image/svg+xml,{encodeURIComponent(t.qr)}" alt="QR code for the sign-in link" width="168" height="168" /><figcaption>Scan to sign in on your phone</figcaption></figure>
      {/if}
    </div>
    <p class="state" role="status">
      {#if t.state === 'waiting'}<span class="spin" aria-hidden="true"><Loader size={16} /></span>Waiting for sign-in…
      {:else if t.state === 'starting'}<span class="spin" aria-hidden="true"><Loader size={16} /></span>{t.step || 'Asking Tailscale for a link'}…
      {:else if t.state === 'failed'}<span class="c-bad">Sign-in failed: {t.error}</span>
      {:else if t.state === 'done'}<span class="c-ok">Signed in. {where} is on your tailnet.</span>{/if}
    </p>
  {/if}
</Card>

<Card title="After you sign in">
  {#each AFTER as a (a)}<p class="c-note"><Check /><span>{a}</span></p>{/each}
</Card>

<button class="c-link skip" onclick={onskip}>Skip Tailscale. The panel then only works at home.</button>

<style>
  .cmd { align-self: stretch; }
  .two { display: flex; gap: 28px; flex-wrap: wrap; align-items: flex-start; }
  ol { list-style: none; margin: 0; padding: 0; flex: 1 1 360px; min-width: 0; display: flex; flex-direction: column; gap: 18px; }
  li { display: flex; gap: 14px; }
  li > div { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
  li strong { font-weight: 600; color: var(--text-muted); }
  .now strong, .past strong { color: var(--text); }
  .mark { flex: none; width: 28px; height: 28px; border-radius: 50%; display: inline-grid; place-items: center; border: 1.5px solid var(--border-strong); color: var(--text-muted); font-size: 0.867rem; font-weight: 600; }
  .now .mark { background: var(--accent); border-color: transparent; color: var(--on-accent); }
  .past .mark { background: var(--ok-soft); border-color: transparent; color: var(--ok); }
  .go { display: inline-flex; align-items: center; gap: 8px; min-height: 38px; padding: 0 16px; border-radius: var(--radius-sm); background: var(--accent); color: var(--on-accent); font-weight: 600; }
  figure { margin: 0; display: flex; flex-direction: column; gap: 10px; align-items: center; font-size: 0.834rem; color: var(--text-muted); }
  img { background: #fff; border-radius: 12px; }
  .state { display: flex; gap: 10px; align-items: center; padding-top: 14px; border-top: 1px solid var(--border); color: var(--text-muted); font-size: 0.9rem; }
  .state:empty { display: none; }
  .spin { color: var(--accent); display: inline-flex; animation: spin 1.4s linear infinite; }
  @keyframes spin { to { transform: rotate(1turn); } }
  @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
  .skip { align-self: flex-start; }
</style>
