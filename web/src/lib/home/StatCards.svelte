<script lang="ts">
  // Four answers at a glance, each opening its page. Only what this server reports.
  import type { Component } from 'svelte';
  import Meter from '../components/Meter.svelte';
  import { Archive, ChevronRight, Gauge, HardDrive, ShieldCheck, Thermometer } from '../icons';
  import { can, has } from '../api.svelte';
  import { live } from '../state/live.svelte';
  import { fmtAgo } from '../time.svelte';
  import { fmtBytes, fmtGb } from '../format';
  import { ui } from '../state/ui.svelte';

  interface Stat { id: string; icon: Component; label: string; href?: string; value: string; detail: string; bad?: boolean; fill?: number }

  const stats = $derived.by((): Stat[] => {
    const out: Stat[] = [];
    if (has('backup')) {
      const r = live.lastBackupRun;
      out.push({
        id: 'backups', icon: Archive, label: 'Backups', href: '#/backups', bad: !!r && !r.ok && !r.running,
        value: !r ? 'None yet' : r.running ? 'Running now' : r.ok ? 'Worked' : 'Failed',
        detail: r ? [fmtAgo(r.end), ...(r.sizeGb ? [fmtGb(r.sizeGb, true)] : []), ...(live.backups[0]?.encrypted ? ['encrypted'] : [])].join(' · ') : 'No backups yet',
      });
    }
    const sec = live.security;
    if (sec) {
      const broken = sec.firewall.filter((f) => !f.ok).length;
      const infected = sec.clamav?.infected ?? 0;
      out.push({
        id: 'security', icon: ShieldCheck, label: 'Security', href: '#/security', bad: !!(broken || infected),
        value: infected ? `${infected} infected` : broken ? 'Firewall changed' : sec.clamav ? 'Nothing found' : 'All in place',
        detail: [...(sec.clamav ? [`Scan ${fmtAgo(sec.clamav.at)}`] : []), ...(sec.firewall.length ? [broken ? `${broken} rule${broken === 1 ? '' : 's'} missing` : 'firewall intact'] : []), ...(sec.banned !== null ? [`${sec.banned} banned`] : [])].join(' · '),
      });
    }
    if (live.disk)
      out.push({ id: 'storage', icon: HardDrive, label: 'Storage', href: has('storage') ? '#/storage' : undefined, value: `${fmtGb(live.disk.totalGb - live.disk.usedGb)} free`, detail: `of ${fmtGb(live.disk.totalGb)}`, fill: live.disk.usedGb / live.disk.totalGb });
    const u = live.usage;
    if (u && can('server', 'look'))
      out.push({ id: 'usage', icon: Gauge, label: 'Memory', href: '#/resources', value: `${fmtBytes(u.memTotal - u.memUsed, true)} free`, detail: `of ${fmtBytes(u.memTotal, true)}${u.cpu === undefined ? '' : ` · processor ${Math.round(u.cpu)}%`}`, fill: u.memUsed / u.memTotal });
    const t = live.temps.at(-1);
    if (t !== undefined)
      out.push({ id: 'temp', icon: Thermometer, label: 'Temperature', value: `${Math.round(t)}°C`, detail: `Peak ${Math.round(Math.max(...live.temps))}°C lately`, bad: t >= 80 });
    return ui.device === 'phone' ? out.slice(0, 4) : out;
  });
</script>

{#if stats.length}
  <div class="grid live">
    {#each stats as s (s.id)}
      {@const Icon = s.icon}
      <svelte:element this={s.href ? 'a' : 'div'} class="stat" href={s.href}>
        <span class="top"><Icon size={16} /><span class="c-eyebrow">{s.label}</span>{#if s.href}<span class="chev"><ChevronRight size={15} /></span>{/if}</span>
        <strong class="num" class:c-bad={s.bad}>{s.value}</strong>
        <span class="d">{s.detail}</span>
        {#if s.fill !== undefined}<Meter value={s.fill} tone={s.fill > 0.9 ? 'warn' : 'accent'} label="{s.label} used" />{/if}
      </svelte:element>
    {/each}
  </div>
{/if}

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(172px, 100%), 1fr)); gap: 16px; }
  @media (max-width: 639px) { .grid { grid-template-columns: 1fr 1fr; gap: 12px; } }
  .stat { display: flex; flex-direction: column; gap: 7px; padding: 18px; min-width: 0; border-radius: var(--radius-lg); background: var(--card-bg, var(--surface)); border: 1px solid var(--border); color: var(--text); }
  a.stat:hover { text-decoration: none; border-color: var(--border-strong); }
  .top { display: flex; align-items: center; gap: 8px; color: var(--text-muted); }
  .chev { margin-left: auto; display: inline-flex; }
  strong { font-size: 1.267rem; font-weight: 700; letter-spacing: -0.015em; line-height: 1.3; }
  .d { color: var(--text-muted); font-size: 0.867rem; }
</style>
