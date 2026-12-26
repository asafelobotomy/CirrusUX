<script lang="ts">
  // When backups run: every day, on chosen weekdays, or on a day of the month.
  import Segmented from '../../lib/components/Segmented.svelte';
  import Button from '../../lib/components/Button.svelte';
  import { Calendar, Plus, X } from '../../lib/icons';
  import { sleeps } from '../../lib/api.svelte';
  import { nextBackup, wizard } from '../../lib/setup/wizard.svelte';
  import { DAY_NAMES, DAYS, howOften, MAX_TIMES, ordinal, scheduleError } from '../../lib/setup/plan';
  import type { Schedule } from '../../lib/setup/types';

  const b = $derived(wizard.a.backup);
  const bad = $derived(b ? scheduleError(b) : '');
  const EVERY = [{ value: 'day', label: 'Every day' }, { value: 'week', label: 'Every week' }, { value: 'month', label: 'Every month' }] as { value: Schedule['every']; label: string }[];

  function every(e: Schedule['every']) {
    const s = wizard.a.backup ?? { every: e, times: ['03:30'] };
    wizard.a.backup = { ...s, every: e, days: e === 'week' ? (s.days?.length ? s.days : ['Sun']) : s.days, day: e === 'month' ? (s.day ?? 1) : s.day };
  }
  function day(d: string) {
    const days = b!.days ?? [];
    wizard.a.backup!.days = days.includes(d) ? days.filter((x) => x !== d) : [...days, d];
  }
  function addTime() {
    // Twelve hours after the last: two backups a day, evenly.
    const [h, m] = (b!.times.at(-1) || '03:30').split(':').map(Number);
    let next = '';
    for (let i = 12; i < 36 && (!next || b!.times.includes(next)); i++) next = `${String((h + i) % 24).padStart(2, '0')}:${String(m).padStart(2, '0')}`;
    wizard.a.backup!.times = [...b!.times, next];
  }
</script>

<div class="plan">
  <div class="top">
    <div class="t"><span class="n">Back up</span><span class="h">A full system backup, encrypted.{sleeps() ? ' The server wakes for it and sleeps again.' : ''}</span></div>
    <Segmented label="Back up" bind:value={() => b?.every ?? ('' as Schedule['every']), every} options={EVERY} />
  </div>
  {#if b}
    <div class="when">
      {#if b.every === 'week'}
        <div class="f"><span class="l">On these days</span>
          <div class="days" role="group" aria-label="Days of the week">
            {#each DAYS as d, i (d)}
              {@const on = b.days?.includes(d) ?? false}
              <button type="button" class:on aria-pressed={on} aria-label={DAY_NAMES[i]} onclick={() => day(d)}>{d}</button>
            {/each}
          </div>
        </div>
      {:else if b.every === 'month'}
        <label class="f"><span class="l">On the</span>
          <select class="c-input" bind:value={wizard.a.backup!.day}>{#each Array.from({ length: 28 }, (_, i) => i + 1) as n (n)}<option value={n}>{ordinal(n)}</option>{/each}</select>
        </label>
      {/if}
      <div class="f"><span class="l">At</span>
        <div class="times">
          {#each b.times as t, i (i)}
            <span class="time">
              <input type="time" value={t} aria-label="Backup time {i + 1}" onchange={(e) => (wizard.a.backup!.times[i] = e.currentTarget.value)} />
              {#if b.times.length > 1}<button type="button" aria-label="Remove {t}" onclick={() => (wizard.a.backup!.times = b.times.filter((_, j) => j !== i))}><X size={13} /></button>{/if}
            </span>
          {/each}
          {#if b.times.length < MAX_TIMES}<Button size="sm" variant="ghost" onclick={addTime}>{#snippet icon()}<Plus />{/snippet}Add a time</Button>{/if}
        </div>
      </div>
    </div>
    {#if bad}<p class="c-note c-bad" role="status"><Calendar /><span>{bad}</span></p>
    {:else}<p class="c-note"><Calendar /><span>Backs up {howOften(b)}. Next: <strong>{nextBackup(b)}</strong>.</span></p>{/if}
  {:else}
    <p class="c-note"><Calendar /><span>Backs up on a schedule written in the terminal (<code>{wizard.view!.server?.backupText}</code>). Choose one above to replace it.</span></p>
  {/if}
</div>

<style>
  .plan { display: flex; flex-direction: column; gap: 14px; padding: 16px 0; border-bottom: 1px solid var(--border); }
  .plan:first-child { padding-top: 0; }
  .top { display: flex; gap: 14px 20px; flex-wrap: wrap; align-items: center; }
  .t { display: flex; flex-direction: column; gap: 3px; flex: 1 1 260px; }
  .n { font-weight: 600; }
  .h { color: var(--text-muted); font-size: 0.867rem; line-height: 1.45; }
  .when { display: flex; gap: 18px 28px; flex-wrap: wrap; align-items: flex-end; padding: 14px; border-radius: var(--radius-sm); background: var(--surface-2); border: 1px solid var(--border); }
  .f { display: flex; flex-direction: column; gap: 6px; }
  .l { font-size: 0.867rem; font-weight: 500; color: var(--text-muted); }
  .days, .times { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
  .days button { width: 44px; height: 38px; border-radius: var(--radius-sm); border: 1px solid var(--border-strong); background: var(--bg); color: var(--text-muted); font-size: 0.867rem; font-weight: 600; }
  .days button:hover { color: var(--text); }
  .days .on, .days .on:hover { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .time { display: inline-flex; align-items: center; gap: 4px; height: 38px; padding: 0 8px 0 12px; border-radius: var(--radius-sm); border: 1px solid var(--border-strong); background: var(--bg); }
  .time input { border: 0; background: none; font-family: var(--font-mono); font-size: 0.934rem; padding: 0; color: var(--text); }
  .time button { display: inline-flex; padding: 6px; border: 0; background: none; color: var(--text-faint); }
  .time button:hover { color: var(--text); }
  .c-note strong { color: var(--text); }
  @media (max-width: 480px) { .days button { width: 40px; } }
</style>
