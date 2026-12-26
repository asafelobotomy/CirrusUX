<script lang="ts">
  import Head from './Head.svelte';
  import Row from './Row.svelte';
  import Note from './Note.svelte';
  import BackupPlan from './BackupPlan.svelte';
  import Card from '../../lib/components/Card.svelte';
  import Segmented from '../../lib/components/Segmented.svelte';
  import Toggle from '../../lib/components/Toggle.svelte';
  import { mode } from '../../lib/api.svelte';
  import { wizard } from '../../lib/setup/wizard.svelte';
  import { nameError } from '../../lib/setup/plan';
  import { Lock } from '../../lib/icons';

  const h = $derived(wizard.view!.server);
  const bad = $derived(nameError(wizard.a.name));

  // A value set in the terminal that isn't one of the choices stays choosable.
  const choices = <T extends string | number>(list: { value: T; label: string }[], now: T, label: string) =>
    list.some((o) => o.value === now) ? list : [{ value: now, label }, ...list];
  const sleeps = $derived(choices([{ value: 15, label: '15 min' }, { value: 30, label: '30 min' }, { value: 60, label: '1 hour' }, { value: 0, label: 'Never' }], h?.sleep ?? 30, `${h?.sleep} min`));
  const keeps = $derived(choices([{ value: 7, label: '7' }, { value: 14, label: '14' }, { value: 30, label: '30' }, { value: 0, label: 'All' }], h?.keep ?? 7, `${h?.keep}`));
  const scans = $derived(choices([{ value: 'weekly', label: 'Weekly' }, { value: 'monthly', label: 'Monthly' }, { value: 'off', label: 'Only when I ask' }], h?.scan || 'weekly', 'As set in the terminal'));
</script>

<Head title="How should {mode.server} behave?" lede="The defaults suit most homes, and you can come back to change any of these." />

{#if !h}
  <Note title="Waiting for {mode.server}'s first report" tone="warn"><span>Its schedules appear here when it arrives. You can go on to the other steps meanwhile.</span></Note>
{:else if !h.managed}
  <Note title="{mode.server}'s schedules are changed in the terminal" tone="warn"><span>It wasn't set up with cirrusux-setup init, so the panel leaves them alone.</span></Note>
{/if}

<Card>
  <div>
    {#if h?.sleeps}
      <Row title="Go to sleep after" hint="With nothing using it. Asleep, it wakes when someone opens an app or the panel asks.">
        <Segmented label="Go to sleep after" bind:value={wizard.a.sleep} options={sleeps} />
      </Row>
    {/if}
    {#if h?.backups}
      <BackupPlan />
      <Row title="Keep this many backups" hint="Older ones are removed after a new one is made.">
        <Segmented label="Keep this many backups" bind:value={wizard.a.keep} options={keeps} />
      </Row>
    {:else if h?.managed}
      <Row title="Back up" hint="Not set up yet. Backups are encrypted, and the key for that is made in the terminal: run sudo cirrusux-setup init again there."><span class="faint">Not set up</span></Row>
    {/if}
    {#if h?.scans}
      <Row title="Scan for viruses" hint="ClamAV reads the folders you chose. It only reports; it never deletes.">
        <Segmented label="Scan for viruses" bind:value={wizard.a.scan} options={scans} />
      </Row>
    {/if}
    <div class="last">
      <Toggle bind:checked={wizard.a.updateCheck} label="Check once a day for a new CirrusUX" hint="The gateway asks GitHub which release is the latest. Installing one is always your decision." />
    </div>
  </div>
</Card>

<Card title="The server's name" subtitle="Shown across the panel.">
  <label class="c-field name">Name
    <input class="c-input mono" bind:value={wizard.a.name} maxlength="40" spellcheck="false" autocomplete="off" aria-invalid={!!bad} aria-describedby={bad ? 'name-bad' : undefined} />
    {#if bad}<small id="name-bad" class="c-bad">{bad}</small>{/if}
  </label>
  <p class="c-note"><Lock /><span>Only a label. Its network name, address and Wake-on-LAN stay as set in the terminal, because a wrong address can't undo itself from here.</span></p>
</Card>

<style>
  .last { padding-top: 16px; }
  .last:first-child { padding-top: 0; }
  .name { max-width: 280px; }
</style>
