<script lang="ts">
  // The first-launch setup: takes the whole window, one step at a time.
  // Nothing on the server changes before the last step.
  import type { Component } from 'svelte';
  import Logo from '../../lib/shell/Logo.svelte';
  import StatusDot from '../../lib/components/StatusDot.svelte';
  import Button from '../../lib/components/Button.svelte';
  import Welcome from './Welcome.svelte';
  import Preferences from './Preferences.svelte';
  import People from './People.svelte';
  import ServerStep from './ServerStep.svelte';
  import Pages from './Pages.svelte';
  import Review from './Review.svelte';
  import Done from './Done.svelte';
  import { mode } from '../../lib/api.svelte';
  import { power } from '../../lib/state/power.svelte';
  import { Check, ChevronRight } from '../../lib/icons';
  import { applySetup, goStep, inner, keepDraft, leaveSetup, problem, review, stepAfter, stepNow, wizard } from '../../lib/setup/wizard.svelte';
  import { STEPS, type StepId } from '../../lib/setup/types';

  const SCREENS: Record<StepId | 'done', Component> = { welcome: Welcome, preferences: Preferences, people: People, server: ServerStep, pages: Pages, review: Review, done: Done };
  const step = $derived(stepNow());
  const screen = $derived(`${step}/${inner()}`);
  const Screen = $derived(SCREENS[step]);
  const at = $derived(step === 'done' ? STEPS.length : STEPS.findIndex((s) => s.id === step));
  const middle = $derived(at > 0 && at < STEPS.length - 1);
  const changes = $derived(step === 'review' ? review().flatMap((g) => g.lines).filter((l) => l.change).length : 0);
  const next = $derived(step === 'welcome' ? 'Start' : step === 'review' ? (changes ? `Apply ${changes} ${changes === 1 ? 'change' : 'changes'}` : 'Finish setup') : 'Continue');

  $effect(keepDraft);

  // Each step starts at its own top, and says so to a screen reader.
  let main: HTMLElement | undefined = $state();
  let shown = '';
  $effect(() => {
    if (shown && shown !== screen) {
      window.scrollTo(0, 0);
      main?.querySelector('h1')?.focus({ preventScroll: true });
    }
    shown = screen;
  });

  function forward() {
    if (step === 'review') void applySetup();
    else if (step !== 'done') goStep(stepAfter(step));
  }
</script>

<svelte:head><title>Set up {mode.server} · CirrusUX</title></svelte:head>

<div class="wiz">
  <aside>
    <Logo />
    <nav aria-label="Setup steps">
      {#each STEPS as s, i (s.id)}
        {@const state = i < at ? 'done' : i === at ? 'on' : 'todo'}
        <svelte:element this={step === 'done' ? 'span' : 'a'} class="st {state}" href={step === 'done' ? undefined : `#/setup/${s.id}`} aria-current={state === 'on' ? 'step' : undefined}>
          <span class="mark" aria-hidden="true">{#if state === 'done'}<Check size={14} strokeWidth={2.5} />{:else}{i + 1}{/if}</span>
          <span class="lab">{s.label}{#if state === 'done'}<span class="sr-only">, done</span>{/if}</span>
        </svelte:element>
      {/each}
    </nav>
    <div class="who">
      <span class="srv"><StatusDot tone={power.state === 'awake' ? 'ok' : power.state === 'unreachable' ? 'warn' : 'sleep'} /><span class="mono">{mode.server}</span></span>
      {#if mode.user}<span>Setting up as {mode.user}, {mode.local ? 'with a password' : mode.dev ? 'on this computer' : 'through your sign-in provider'}.</span>{/if}
      {#if step !== 'done'}<button class="c-link" onclick={() => void leaveSetup()}>Leave and finish later</button>{/if}
    </div>
  </aside>

  <main id="main" bind:this={main} class:wide={step === 'people'}>
    {#key step}<div class="screen"><Screen /></div>{/key}
    {#if step !== 'done' && !inner()}
      <span class="push"></span>
      {#if wizard.error}<p class="err" role="alert">{wizard.error}</p>{/if}
      <footer>
        {#if at > 0}<Button size="lg" onclick={() => goStep(stepAfter(step as StepId, -1))}>Back</Button>{/if}
        <span class="say">Step {at + 1} of {STEPS.length}. Nothing on {mode.server} changes until you confirm on the last step.</span>
        {#if middle}<Button size="lg" variant="ghost" onclick={forward}>Skip this step</Button>{/if}
        <Button size="lg" variant="primary" disabled={step === 'review' && (wizard.applying || !!problem() || !wizard.view?.server)} onclick={forward}>
          {wizard.applying ? 'Applying…' : next}<ChevronRight size={16} />
        </Button>
      </footer>
    {/if}
  </main>
</div>

<style>
  .wiz { min-height: 100dvh; display: flex; background: radial-gradient(1000px 520px at 70% 0%, color-mix(in oklab, var(--accent) 7%, transparent), transparent 70%); }
  aside {
    flex: 0 0 250px; padding: 32px 20px; border-right: 1px solid var(--border); background: var(--surface);
    display: flex; flex-direction: column; gap: 28px; position: sticky; top: 0; height: 100dvh; overflow-y: auto;
  }
  aside > :global(.logo) { padding: 0 10px; }
  nav { display: flex; flex-direction: column; gap: 4px; }
  .st { display: flex; align-items: center; gap: 12px; padding: 8px 10px; border-radius: var(--radius-sm); color: var(--text); font-weight: 500; }
  a.st:hover { text-decoration: none; background: var(--hover); }
  .st.on { background: var(--surface-2); font-weight: 600; }
  .st.todo { color: var(--text-muted); }
  .mark { flex: none; width: 26px; height: 26px; border-radius: 50%; display: inline-grid; place-items: center; font-size: 0.834rem; font-weight: 600; border: 1.5px solid var(--border-strong); }
  .done .mark { background: var(--ok-soft); color: var(--ok); border-color: transparent; }
  .on .mark { background: var(--accent); color: var(--on-accent); border-color: transparent; font-weight: 700; }
  .who { margin-top: auto; padding: 0 10px; display: flex; flex-direction: column; align-items: flex-start; gap: 10px; font-size: 0.867rem; color: var(--text-muted); overflow-wrap: anywhere; }
  .srv { display: inline-flex; gap: 8px; align-items: center; color: var(--text); font-weight: 600; }
  main { flex: 1; min-width: 0; max-width: 900px; padding: 48px 40px 40px; display: flex; flex-direction: column; gap: 28px; }
  main.wide { max-width: 990px; }
  .screen { display: flex; flex-direction: column; gap: 24px; animation: enter var(--dur-3) var(--ease); }
  @keyframes enter { from { opacity: 0; transform: translateY(6px); } }
  .push { flex: 1; }
  .err { padding: 12px 14px; border-radius: var(--radius-sm); background: var(--bad-soft); color: var(--text); border: 1px solid color-mix(in oklab, var(--bad) 40%, transparent); }
  footer { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; padding-top: 20px; border-top: 1px solid var(--border); }
  .say { flex: 1 1 220px; font-size: 0.867rem; color: var(--text-faint); }
  footer :global(.btn span) { display: inline-flex; align-items: center; gap: 8px; }

  @media (max-width: 860px) {
    .wiz { flex-direction: column; }
    aside { position: static; height: auto; flex: none; padding: 16px; gap: 14px; border-right: 0; border-bottom: 1px solid var(--border); }
    aside > :global(.logo) { padding: 0; }
    nav { flex-direction: row; justify-content: space-between; gap: 2px; }
    .st { padding: 4px; gap: 8px; }
    .st.on { padding-right: 12px; }
    .st:not(.on) .lab { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    .who { margin: 0; padding: 0; flex-direction: row; flex-wrap: wrap; align-items: center; gap: 6px 14px; }
    main { padding: 28px 16px calc(28px + env(safe-area-inset-bottom)); }
    footer .say { order: -2; flex-basis: 100%; }
  }
  @media (max-width: 520px) { footer :global(.btn.primary) { order: -1; flex: 1 1 100%; } footer :global(.btn.ghost) { margin-left: auto; } }
</style>
