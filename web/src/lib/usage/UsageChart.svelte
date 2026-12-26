<script lang="ts">
  // One measure over time: one line, or two of the same kind. A stretch the
  // server slept through is a gap. Hover, tap or the arrow keys read a point.
  import { fmtDayTime } from '../time.svelte';
  import { nearest, niceTop, points, stretches, type Sample } from './series';

  interface Line { name: string; pick: (s: Sample) => number | undefined; tone?: 'accent' | 'sleep' }
  let { title, samples, from, to, lines, fmt, top }: {
    title: string; samples: Sample[]; from: number; to: number; lines: Line[]; fmt: (v: number) => string;
    /** The axis's top, when it is known (100%, all the memory). */
    top?: number;
  } = $props();

  const W = 1000, H = 150;
  const data = $derived(lines.map((l) => ({ ...l, tone: l.tone ?? 'accent', list: points(samples, l.pick, from) })));
  const max = $derived(top ?? niceTop(Math.max(0, ...data.flatMap((d) => d.list.map((p) => p.v)))));
  const x = (t: number) => ((t - from) / (to - from)) * W;
  const y = (v: number) => H - (Math.min(v, max) / max) * H;
  const path = (list: { t: number; v: number }[]) => list.map((p, i) => `${i ? 'L' : 'M'}${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`).join('');
  const empty = $derived(data.every((d) => !d.list.length));

  let at = $state<number | null>(null);
  const here = $derived(at === null ? [] : data.map((d) => ({ ...d, p: nearest(d.list, at!) })).filter((d) => d.p));
  const when = $derived(here[0]?.p?.t ?? at);
  function move(e: PointerEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    at = from + Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * (to - from);
  }
  function key(e: KeyboardEvent) {
    const step = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (e.key === 'Escape') at = null;
    if (!step) return;
    e.preventDefault();
    at = Math.max(from, Math.min(to, (at ?? to) + (step * (to - from)) / 96));
  }
  const sum = (list: { v: number }[]) => (list.length ? { now: list.at(-1)!.v, most: Math.max(...list.map((p) => p.v)), mean: list.reduce((n, p) => n + p.v, 0) / list.length } : null);
</script>

<div class="head">
  <h3>{title}</h3>
  <p class="read" aria-live="polite">
    {#if at !== null && when !== null}
      <span class="muted">{fmtDayTime(new Date(when * 1000))}</span>
      {#each here as d (d.name)}<span>{#if lines.length > 1}<i class={d.tone}></i>{d.name}{' '}{/if}<strong>{fmt(d.p!.v)}</strong></span>{:else}<span class="muted">no report</span>{/each}
    {:else}
      {#each data as d (d.name)}{@const s = sum(d.list)}{#if s}<span>{#if lines.length > 1}<i class={d.tone}></i>{d.name}{' '}{/if}<strong>{fmt(s.now)}</strong> <span class="muted">most {fmt(s.most)}</span></span>{/if}{/each}
    {/if}
  </p>
</div>
{#if empty}
  <p class="muted c-small">Nothing in this time.</p>
{:else}
  <div class="plot">
    <span class="tick" style:top="0">{fmt(max)}</span><span class="tick" style:top="50%">{fmt(max / 2)}</span>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div class="area" role="group" tabindex="0" aria-label="{title}: left and right arrows read each point" onpointermove={move} onpointerdown={move} onpointerleave={() => (at = null)} onkeydown={key} onblur={() => (at = null)}>
      <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" aria-hidden="true">
        {#each [0, 0.5, 1] as g}<line class="grid" x1="0" x2={W} y1={H * g} y2={H * g} />{/each}
        {#each data as d (d.name)}
          {#each stretches(d.list) as s (s[0].t)}
            {#if lines.length === 1 && s.length > 1}<path class="fill {d.tone}" d="{path(s)}L{x(s.at(-1)!.t).toFixed(1)},{H}L{x(s[0].t).toFixed(1)},{H}Z" />{/if}
            <path class="line {d.tone}" d={s.length > 1 ? path(s) : `${path(s)}h1`} />
          {/each}
        {/each}
        {#if when !== null}<line class="cross" x1={x(when)} x2={x(when)} y1="0" y2={H} />{/if}
      </svg>
      {#each here as d (d.name)}<b class={d.tone} style:left="{x(d.p!.t) / 10}%" style:top="{(y(d.p!.v) / H) * 100}%"></b>{/each}
    </div>
  </div>
{/if}
<table class="sr-only"><caption>{title}</caption><thead><tr><th></th><th>Now</th><th>Average</th><th>Most</th></tr></thead>
  <tbody>{#each data as d (d.name)}{@const s = sum(d.list)}{#if s}<tr><th>{d.name}</th><td>{fmt(s.now)}</td><td>{fmt(s.mean)}</td><td>{fmt(s.most)}</td></tr>{/if}{/each}</tbody></table>

<style>
  .head { display: flex; justify-content: space-between; align-items: baseline; gap: 4px 16px; flex-wrap: wrap; }
  h3 { font-size: 1rem; font-weight: 600; }
  .read { display: flex; gap: 4px 16px; flex-wrap: wrap; font-size: 0.867rem; font-variant-numeric: tabular-nums; }
  .read i { display: inline-block; width: 10px; height: 10px; border-radius: 3px; margin-right: 6px; background: currentColor; }
  .plot { display: grid; grid-template-columns: 68px 1fr; position: relative; height: 130px; margin-bottom: 6px; }
  .tick { position: absolute; left: 0; font-size: 0.78rem; line-height: 1; color: var(--text-faint); font-variant-numeric: tabular-nums; }
  .area { grid-column: 2; position: relative; height: 100%; touch-action: pan-y; cursor: crosshair; }
  .area:focus-visible { outline: 2px solid var(--accent); outline-offset: 4px; border-radius: 4px; }
  svg { width: 100%; height: 100%; display: block; overflow: visible; }
  .accent { color: var(--accent); } .sleep { color: var(--sleep); }
  .grid, .cross { stroke: var(--border); stroke-width: 1; vector-effect: non-scaling-stroke; }
  .cross { stroke: var(--text-faint); }
  .line { fill: none; stroke: currentColor; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .fill { fill: currentColor; opacity: 0.12; }
  b { position: absolute; width: 10px; height: 10px; margin: -5px 0 0 -5px; border-radius: 50%; background: currentColor; box-shadow: 0 0 0 2px var(--surface); pointer-events: none; }
  @media (max-width: 639px) { .plot { grid-template-columns: 56px 1fr; } }
</style>
