<script lang="ts">
  // The server's power, awake or waking: how long, what comes next, and
  // today's sleep. Asleep has its own card (AsleepHome).
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import Meter from '../components/Meter.svelte';
  import TimelineWidget from '../widgets/TimelineWidget.svelte';
  import { Check, Clock, Coffee, Loader, Moon, Sun, TriangleAlert, Zap } from '../icons';
  import { has, mode, sleeps } from '../api.svelte';
  import { agentCan, live, needsAgent } from '../state/live.svelte';
  import { power, sleepsInMs, WAKE_STEPS } from '../state/power.svelte';
  import { confirmAllowSleep, confirmSleepNow, confirmStayAwake } from '../state/actions';
  import { clock, fmtDayTime, fmtDuration, fmtTime } from '../time.svelte';
  import { unitName } from './words';

  const inMs = $derived(sleepsInMs());
  const idle = $derived(inMs === null ? 0 : 1 - Math.min(1, inMs / (live.idle.idleMin * 60_000)));
  const stay = $derived(power.stayAwakeUntil);
  const holding = $derived(stay === 'forever' || (stay instanceof Date && stay.getTime() > clock.now));
  const why = $derived([...live.timeline].reverse().find((s) => s.state === 'awake')?.reason ?? power.transitions.at(-1)?.reason);
  const next = $derived(live.nextWakes[0] ?? null);
  const can = $derived(sleeps() && has('stay-awake'));
</script>

<Card>
  <div class="grid" class:one={!sleeps()}>
    <div class="left">
      <div class="head">
        <span class="orb {power.state}" aria-hidden="true">{#if power.state === 'waking'}<span class="spin"><Loader size={24} /></span>{:else}<Sun size={24} />{/if}</span>
        <div>
          <p class="c-state" aria-live="polite">{power.state === 'waking' ? `Waking ${mode.server}` : `${sleeps() ? 'Awake' : 'Up'} for ${fmtDuration(clock.now - power.since.getTime())}`}</p>
          <p class="muted c-small">{power.state === 'waking' ? 'This usually takes 20 to 30 seconds.' : `Since ${fmtTime(power.since)}${why ? `. ${why}` : ''}`}</p>
        </div>
      </div>

      {#if power.state === 'waking'}
        <ol class="steps">
          {#each WAKE_STEPS as s, i}
            <li class:done={i < power.wakeStep} class:now={i === power.wakeStep}><span class="tick" aria-hidden="true">{#if i < power.wakeStep}<Check size={12} />{/if}</span>{s}</li>
          {/each}
        </ol>
      {:else if sleeps()}
        {#if power.reasons.length}
          <p class="c-note"><Zap />In use, so it stays awake: {power.reasons.join(', ')}.</p>
        {:else if holding}
          <p class="c-note"><Coffee />Kept awake {stay === 'forever' ? 'until you let it sleep' : `until ${fmtTime(stay as Date)}`}.</p>
        {:else if inMs !== null}
          <div class="count">
            <span class="c-between"><span class="muted lab"><Moon size={15} />Goes to sleep in</span><strong class="num">about {fmtDuration(inMs)}</strong></span>
            <Meter value={idle} tone="sleep" label="Idle time before sleep" />
            <span class="faint c-small">Nothing is using it. It sleeps after {live.idle.idleMin} minutes idle.</span>
          </div>
        {:else if !live.idle.idleMin}
          <p class="c-note"><Coffee />Set to never sleep by itself.</p>
        {/if}
        {#if can}
          <div class="c-row">
            {#if holding}
              <Button disabled={!agentCan('allow_sleep')} title={needsAgent('allow_sleep')} onclick={() => confirmAllowSleep()}>{#snippet icon()}<Moon />{/snippet}Let it sleep…</Button>
            {:else}
              <span class="muted">Keep it awake for</span>
              <div class="hold">
                {#each [{ m: 30, l: '30 min' }, { m: 120, l: '2 hours' }, { m: 'forever', l: 'Until I say' }] as const as o}
                  <button disabled={!agentCan('stay_awake')} title={needsAgent('stay_awake')} onclick={() => confirmStayAwake(o.m)}>{o.l}</button>
                {/each}
              </div>
            {/if}
            <Button variant="ghost" disabled={!agentCan('sleep_now')} title={needsAgent('sleep_now')} onclick={() => confirmSleepNow()}>{#snippet icon()}<Moon />{/snippet}Sleep now…</Button>
          </div>
        {/if}
      {/if}
      {#if power.notice}<p class="c-note c-warn" role="status"><TriangleAlert />{power.notice}</p>{/if}
    </div>
    {#if sleeps()}
      <div class="today">
        <TimelineWidget />
        {#if next}<p class="c-note next"><Clock />Next planned wake: {unitName(next.unit)}, {fmtDayTime(next.at)}</p>{/if}
      </div>
    {/if}
  </div>
</Card>

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(360px, 100%), 1fr)); gap: 32px; }
  .one { grid-template-columns: 1fr; }
  .left { display: flex; flex-direction: column; gap: 16px; min-width: 0; }
  .head { display: flex; align-items: center; gap: 16px; }
  .orb { flex: none; display: grid; place-items: center; width: 52px; height: 52px; border-radius: 50%; color: var(--ok); background: var(--ok-soft); box-shadow: 0 0 0 6px color-mix(in oklab, var(--ok) 7%, transparent); }
  .orb.waking { color: var(--info); background: var(--info-soft); box-shadow: 0 0 0 6px color-mix(in oklab, var(--info) 7%, transparent); }
  .spin { display: inline-flex; animation: spin 1.1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
  .count { display: flex; flex-direction: column; gap: 9px; }
  .lab { display: inline-flex; align-items: center; gap: 8px; }
  .hold { display: inline-flex; flex-wrap: wrap; padding: 3px; gap: 2px; border-radius: 11px; background: var(--bg); border: 1px solid var(--border); }
  .hold button { min-height: 32px; padding: 0 13px; border: 0; border-radius: 8px; background: none; color: var(--text-muted); font-size: 0.867rem; font-weight: 600; }
  .hold button:hover:not(:disabled) { background: var(--surface-3); color: var(--text); }
  .hold button:disabled { opacity: 0.5; cursor: not-allowed; }
  .today { display: flex; flex-direction: column; justify-content: space-between; gap: 16px; padding: 16px; border-radius: 12px; background: var(--surface-2); border: 1px solid var(--border); min-width: 0; }
  .today :global(.tl) { height: auto; }
  .next { padding-top: 12px; border-top: 1px solid var(--border); }
  .steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 9px; }
  .steps li { display: flex; align-items: center; gap: 10px; color: var(--text-faint); }
  .steps .done { color: var(--text-muted); }
  .steps .now { color: var(--text); font-weight: 600; }
  .tick { display: grid; place-items: center; width: 18px; height: 18px; border-radius: 50%; border: 1.5px solid var(--border-strong); }
  .done .tick { background: var(--ok); border-color: var(--ok); color: var(--bg); }
  .now .tick { border-color: var(--info); }
</style>
