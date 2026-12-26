<script lang="ts">
  import Head from './Head.svelte';
  import Note from './Note.svelte';
  import FirstApps from './FirstApps.svelte';
  import Card from '../../lib/components/Card.svelte';
  import CodeLine from '../../lib/components/CodeLine.svelte';
  import IconTile from '../../lib/components/IconTile.svelte';
  import Toggle from '../../lib/components/Toggle.svelte';
  import * as Icons from '../../lib/icons';
  import { mode } from '../../lib/api.svelte';
  import { FEATURES, featureBlocked, featureOn, withFeature } from '../../lib/setup/plan';
  import { goStep, wizard } from '../../lib/setup/wizard.svelte';

  const v = $derived(wizard.view!);
  const tiles = $derived(FEATURES.map((f) => ({ ...f, on: featureOn(wizard.a.pages, f.id), blocked: featureBlocked(v, f.id) })));
  const closed = $derived(tiles.some((t) => t.blocked === 'closed' && !featureOn(v.pages.on, t.id)));
  const where = $derived(v.pages.closed.map((m) => (m === 'gateway' ? mode.gateway : mode.server)));
  const icon = (n: string) => Icons[n as keyof typeof Icons] ?? Icons.Package;
  const assistantOn = $derived(wizard.a.assistant !== 'off');
</script>

<Head title="What do you want it to do?" lede="Turn on the parts you'll use. You can come back to change them." />

<Card title="Optional pages" subtitle="Each adds a part of CirrusUX. Off ones stay out of the menu and out of the way.">
  {#if closed && v.server?.managed}
    <Note title="Switching a page on needs your go-ahead in the terminal" tone="warn">
      <span>Each one lets the panel do more on the machine, so only someone who can sign in to {where.join(' and ') || mode.server} can allow it. Run this there, then come back:</span>
      <div class="cmd"><CodeLine text={v.reopen} label="Copy the command" /></div>
    </Note>
  {/if}
  <div class="c-grid" style="--min: 330px">
    {#each tiles as t (t.id)}
      {@const Icon = icon(t.icon)}
      <div class="feat" class:on={t.on} class:off={!!t.blocked && !t.on} inert={!!t.blocked && !t.on}>
        <IconTile tone={t.on ? 'accent' : 'neutral'} size={36}><Icon /></IconTile>
        <div class="c-grow">
          <Toggle label={t.label} hint={t.blocked === 'apps' ? `Needs the apps module, for its containers. ${mode.server} doesn't have it.` : t.hint}
            bind:checked={() => t.on, (on) => (wizard.a.pages = withFeature(wizard.a.pages, t.id, on))} />
        </div>
      </div>
    {/each}
    <div class="feat" class:on={assistantOn}>
      <IconTile tone={assistantOn ? 'accent' : 'neutral'} size={36}><Icons.Sparkles /></IconTile>
      <div class="c-item"><span>{v.panel.assistantName || 'Assistant'}</span><span>You chose {assistantOn ? 'On' : 'Off'} in <button class="c-link" onclick={() => goStep('preferences')}>Preferences</button>.</span></div>
    </div>
  </div>
</Card>

<FirstApps />

<style>
  .feat { display: flex; gap: 14px; align-items: flex-start; padding: 14px; border-radius: var(--radius-sm); background: var(--surface-2); border: 1px solid var(--border); }
  .feat.on { border-color: var(--accent-line); }
  .feat.off { opacity: 0.55; }
  .feat :global(.row) { align-items: flex-start; }
  .feat :global(.txt > :first-child) { font-weight: 600; }
  .cmd { align-self: stretch; }
</style>
