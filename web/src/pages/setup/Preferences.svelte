<script lang="ts">
  import Head from './Head.svelte';
  import Row from './Row.svelte';
  import Card from '../../lib/components/Card.svelte';
  import Segmented from '../../lib/components/Segmented.svelte';
  import ThemePreview from '../../lib/components/ThemePreview.svelte';
  import Toggle from '../../lib/components/Toggle.svelte';
  import { mode } from '../../lib/api.svelte';
  import { allThemes, settings, themeById } from '../../lib/state/settings.svelte';
  import { wizard } from '../../lib/setup/wizard.svelte';
  import type { AssistantLevel } from '../../lib/setup/types';

  const panel = $derived(wizard.view!.panel);
  const LEVELS: { id: AssistantLevel; label: string }[] = [
    { id: 'off', label: 'Off' },
    { id: 'summaries', label: 'On, with summaries only' },
    { id: 'logs', label: 'On, and it may read log lines I select' },
  ];
  function pick(id: string) {
    settings.followSystem = false;
    settings.themeId = id;
  }
</script>

<Head title="Make it yours" lede={mode.live ? 'The look is saved as you choose it, and follows you to every device you open the panel on.' : 'The look is saved as you choose it. This is the demo, so only in this browser.'} />

<Card title="Theme" subtitle="You can make your own later.">
  <div class="themes" role="radiogroup" aria-label="Theme">
    {#each allThemes() as t (t.id)}
      {@const on = !settings.followSystem && settings.themeId === t.id}
      <button type="button" class="theme" class:on role="radio" aria-checked={on} onclick={() => pick(t.id)}>
        <span class="pv"><ThemePreview theme={t} /></span>
        <span class="nm"><strong>{t.name}</strong><span class="muted c-small">{t.scheme === 'dark' ? 'Dark' : 'Light'}</span></span>
      </button>
    {/each}
  </div>
  <Toggle bind:checked={settings.followSystem} label="Follow my device's light or dark setting" hint="Switches between {themeById(settings.lightThemeId).name} and {themeById(settings.darkThemeId).name}." />
</Card>

<Card>
  <div>
    <Row title="Density" hint="How much fits on a page.">
      <Segmented label="Density" bind:value={settings.density} options={[{ value: 'comfortable', label: 'Comfortable' }, { value: 'compact', label: 'Compact' }]} />
    </Row>
    <Row title="Text size">
      <Segmented label="Text size" bind:value={settings.textScale} options={[{ value: 0.9, label: 'S' }, { value: 1, label: 'M' }, { value: 1.12, label: 'L' }, { value: 1.25, label: 'XL' }]} />
    </Row>
    <Row title="Clock" hint="Times are shown in {mode.tz}.">
      <Segmented label="Clock" bind:value={settings.clock} options={[{ value: '24', label: '24 hour' }, { value: '12', label: '12 hour' }]} />
    </Row>
    <Row title={panel.assistantName || 'Assistant'} hint={panel.assistantReady ? 'Answers questions about the server in plain words. It uses an outside service. This one waits for the last step.' : 'Answers questions about the server in plain words. It uses an outside service, and needs its key in gateway.env first (docs/CONFIG.md).'} last>
      <div class="radios" role="radiogroup" aria-label="Assistant">
        {#each LEVELS as l (l.id)}
          <label class:off={l.id !== 'off' && !panel.assistantReady}>
            <input type="radio" name="assistant" value={l.id} bind:group={wizard.a.assistant} disabled={l.id !== 'off' && !panel.assistantReady} /> {l.label}
          </label>
        {/each}
      </div>
    </Row>
  </div>
</Card>

<style>
  .themes { display: grid; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); gap: 12px; }
  .theme { display: flex; flex-direction: column; gap: 10px; padding: 10px; border-radius: var(--radius); background: var(--surface-2); border: 1px solid var(--border); box-shadow: 0 0 0 1px transparent; text-align: left; }
  .theme:hover { border-color: var(--border-strong); }
  .theme.on { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .pv { display: block; height: 84px; }
  .nm { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; }
  .nm strong { font-weight: 600; }
  .radios { display: flex; flex-direction: column; gap: 2px; }
  .radios label { display: flex; align-items: center; gap: 10px; min-height: 36px; cursor: pointer; }
  .radios .off { opacity: 0.55; cursor: not-allowed; }
  input[type='radio'] { width: 17px; height: 17px; margin: 0; accent-color: var(--accent); }
</style>
