<script lang="ts">
  import { tzLabel } from '../lib/time.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Toggle from '../lib/components/Toggle.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import ThemePreview from '../lib/components/ThemePreview.svelte';
  import { activeTheme, allThemes, effectiveAccent, GRADIENTS, settings } from '../lib/state/settings.svelte';
  import { boards, resetBoards } from '../lib/state/layout.svelte';
  import { ask, go, toast, ui } from '../lib/state/ui.svelte';
  import { api, isOwner, mode } from '../lib/api.svelte';
  import { live } from '../lib/state/live.svelte';
  import { openSetup, wizard } from '../lib/setup/wizard.svelte';

  const uiVersion = __CIRRUSUX_VERSION__;
  // What matters is the protocol the gateway and agent speak (the banner at the top
  // says so); a different version number alone is only worth a note.
  const mismatch = $derived(mode.live && !live.agentTooOld && !live.gatewayTooOld && ((mode.version && !mode.version.startsWith(uiVersion)) || (live.agentVersion && !live.agentVersion.startsWith(uiVersion))));
  import { Check, Cpu, Download, Image, KeyRound, LayoutDashboard, Lock, Palette, Plug, SquareTerminal, TriangleAlert, Upload, WandSparkles, X } from '../lib/icons';

  const SWATCHES = ['#7c9cff', '#4fe0c4', '#3ecf8e', '#f0a868', '#ff7a90', '#c084fc', '#f5d04a', '#5ec8f2'];
  const summaries = $derived(!mode.live || mode.assistant.enabled);
  const acc = $derived(effectiveAccent());
  const light = $derived(allThemes().filter((t) => t.scheme === 'light'));
  const dark = $derived(allThemes().filter((t) => t.scheme === 'dark'));

  function pickTheme(id: string) {
    settings.followSystem = false;
    settings.themeId = id;
  }

  function upload(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    if (f.size > 5 * 1024 * 1024) return toast('Images up to 5 MB only', 'warn');
    if (mode.live) return void uploadLive(f);
    const r = new FileReader();
    r.onload = () => (settings.wallpaper = { ...settings.wallpaper, kind: 'image', value: String(r.result) });
    r.readAsDataURL(f);
    toast("Demo: the image is lost on reload", 'info');
  }

  // Live, the image goes to the gateway on its own; settings keep only its URL.
  async function uploadLive(f: File) {
    try {
      const { savedAt } = await api<{ savedAt: number }>('/api/wallpaper', { method: 'PUT', body: f, headers: { 'Content-Type': f.type || 'application/octet-stream' } });
      settings.wallpaper = { ...settings.wallpaper, kind: 'image', value: `/api/wallpaper?v=${savedAt}` };
    } catch (e) {
      toast((e as Error).message, 'warn');
    }
  }

  function exportUi() {
    const data = JSON.stringify({ version: 1, settings: $state.snapshot(settings), boards: $state.snapshot(boards) }, null, 2);
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([data], { type: 'application/json' }));
    a.download = 'cirrusux-ui.json';
    a.click();
    URL.revokeObjectURL(a.href);
  }

  function reset() {
    ask({
      title: 'Reset Home?',
      body: 'Home goes back to its first layout, and your boards are deleted. Export your setup first to keep them.',
      command: 'reset the layouts of this account',
      undoNote: 'Only an earlier export brings your boards back.',
      confirmLabel: 'Reset',
      danger: true,
      changelog: 'Reset the Home page',
      run: () => {
        resetBoards();
        toast('Home is reset', 'ok');
      },
    });
  }

  function importUi(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    f.text().then((t) => {
      try {
        const d = JSON.parse(t);
        if (d.settings) Object.assign(settings, d.settings);
        if (d.boards?.list) boards.list = d.boards.list;
        toast('Imported settings and layouts', 'ok');
      } catch {
        toast('That file is not a CirrusUX export', 'warn');
      }
    });
  }
</script>

<div class="c-page">
  <PageHead title="Settings" lede={mode.live ? 'The same on all your devices.' : undefined} />

  <Card title="Theme">
    {#snippet actions()}<Button size="sm" onclick={() => go('theme-editor')}>{#snippet icon()}<Palette />{/snippet}New theme</Button>{/snippet}
    <div class="themes" role="radiogroup" aria-label="Theme">
      {#each allThemes() as t (t.id)}
        {@const on = !settings.followSystem && settings.themeId === t.id}
        <button class="theme" class:on role="radio" aria-checked={on} onclick={() => pickTheme(t.id)}>
          <span class="pvw"><ThemePreview theme={t} /></span>
          <span class="tn">{t.name}{#if on}<Check size={14} />{/if}</span>
          <span class="faint ts">{t.scheme}{t.builtIn ? '' : ' · yours'}</span>
        </button>
      {/each}
    </div>
    <Toggle bind:checked={settings.followSystem} label="Match system" hint="Switches between a light and a dark theme." />
    {#if settings.followSystem}
      <div class="pair">
        <label>Light <select bind:value={settings.lightThemeId}>{#each light as t}<option value={t.id}>{t.name}</option>{/each}</select></label>
        <label>Dark <select bind:value={settings.darkThemeId}>{#each dark as t}<option value={t.id}>{t.name}</option>{/each}</select></label>
      </div>
    {/if}
    <div class="opts">
      <div class="c-tight"><h3 class="c-eyebrow">Density</h3><Segmented label="Density" bind:value={settings.density} options={[{ value: 'comfortable', label: 'Comfortable' }, { value: 'compact', label: 'Compact' }]} /></div>
      <div class="c-tight"><h3 class="c-eyebrow">Text size</h3><Segmented label="Text size" bind:value={settings.textScale} options={[{ value: 0.9, label: 'S' }, { value: 1, label: 'M' }, { value: 1.12, label: 'L' }, { value: 1.25, label: 'XL' }]} /></div>
      <div class="c-tight"><h3 class="c-eyebrow">Clock</h3><Segmented label="Clock" bind:value={settings.clock} options={[{ value: '24', label: '24 hour' }, { value: '12', label: '12 hour' }]} /></div>
    </div>
  </Card>

  {#if wizard.view}
    <Card title={wizard.view.state === 'left' ? 'Finish setting up' : 'Run setup again'} subtitle="Schedules, sign-in, optional pages and first apps. Nothing changes until the last step.">
      {#snippet actions()}<Button size="sm" onclick={() => void openSetup()}>{#snippet icon()}<WandSparkles />{/snippet}{wizard.view?.state === 'left' ? 'Go on' : 'Run setup'}</Button>{/snippet}
    </Card>
  {/if}

  <div class="c-grid" style="--min: 380px">
    <Card title="Accent colour" subtitle="For buttons and highlights.">
      <div class="sw">
        <button class="swatch def" class:on={!settings.accent} onclick={() => (settings.accent = null)} aria-label="Theme default accent" style="--c: {activeTheme().tokens.accent}">{#if !settings.accent}<Check size={14} />{/if}</button>
        {#each SWATCHES as c}
          <button class="swatch" class:on={settings.accent === c} style="--c: {c}" onclick={() => (settings.accent = c)} aria-label="Accent {c}">{#if settings.accent === c}<Check size={14} />{/if}</button>
        {/each}
        <label class="custom" title="Custom colour">
          <input type="color" value={settings.accent ?? activeTheme().tokens.accent} oninput={(e) => (settings.accent = e.currentTarget.value)} aria-label="Custom accent colour" />
        </label>
      </div>
      {#if acc.adjusted}
        <p class="adj"><TriangleAlert size={15} /> {acc.wanted} is hard to read on this theme. Shown as <code>{acc.color}</code>.</p>
      {/if}
    </Card>
    <Card title="Wallpaper" >
      <div class="wps">
        <button class="wp none" class:on={settings.wallpaper.kind === 'none'} onclick={() => (settings.wallpaper.kind = 'none')}>None</button>
        {#each GRADIENTS as g}
          <button class="wp" class:on={settings.wallpaper.kind === 'gradient' && settings.wallpaper.value === g.id} style="background: {g.css}" aria-label="Gradient {g.id}"
            onclick={() => (settings.wallpaper = { ...settings.wallpaper, kind: 'gradient', value: g.id })}></button>
        {/each}
        <label class="wp up" class:on={settings.wallpaper.kind === 'image'}>
          <Image size={18} /><span>Upload</span>
          <input type="file" accept="image/*" aria-label="Upload a wallpaper image" onchange={upload} />
        </label>
      </div>
      {#if settings.wallpaper.kind !== 'none'}
        {#if settings.wallpaper.kind === 'image'}
          <label class="range">Blur <input type="range" min="0" max="60" bind:value={settings.wallpaper.blur} /><span class="num">{settings.wallpaper.blur}px</span></label>
        {/if}
        <label class="range">Dim <input type="range" min="0" max="0.9" step="0.05" bind:value={settings.wallpaper.dim} /><span class="num">{Math.round(settings.wallpaper.dim * 100)}%</span></label>
      {/if}
    </Card>
    <div class="c-stack">
      <Card title="Assistant" subtitle={`What it may be sent when you ask. ${!mode.live || mode.assistant.enabled ? 'To change it, run setup again.' : 'It is off.'}`}>
        <ul class="pol">
          {#each [{ on: summaries, text: 'Summaries, with addresses and paths masked' }, { on: summaries && (!mode.live || mode.assistant.logs), text: 'Log lines, but only the ones you select' }] as p (p.text)}
            <li class:off={!p.on}>{#if p.on}<Check size={15} />{:else}<X size={15} />{/if}{p.text}{p.on ? '' : ': not allowed'}</li>
          {/each}
        </ul>
        <p class="c-note"><Lock /><span>Never sent: secrets, <code>.env</code> files and the contents of your files. What you type in the chat is sent as written, except passwords and keys.</span></p>
        {#if isOwner()}<div><Button onclick={() => go('models')}>{#snippet icon()}<Cpu />{/snippet}Models</Button></div>{/if}
      </Card>
      {#if isOwner()}
        <Card title="Connected apps" subtitle="Use {mode.server} from an AI app on your computer.">
          <div><Button onclick={() => go('connected-apps')}>{#snippet icon()}<Plug />{/snippet}Connect…</Button></div>
        </Card>
        <Card title="Command line" subtitle="Use {mode.server} from a terminal or a script.">
          <div><Button onclick={() => go('command-line')}>{#snippet icon()}<SquareTerminal />{/snippet}Open</Button></div>
        </Card>
      {/if}
      <Card title="Your sign-in" subtitle="Password, codes and signed-in devices.">
        <div><Button onclick={() => go('my-sign-in')}>{#snippet icon()}<KeyRound />{/snippet}Open</Button></div>
      </Card>
    </div>
    <div class="c-stack">
      <Card title="Home page" >
        <div class="c-row">
          <Button onclick={() => { go('home'); ui.editLayout = true; }}>{#snippet icon()}<LayoutDashboard />{/snippet}Edit Home</Button>
          <Button variant="ghost" onclick={reset}>Reset…</Button>
        </div>
      </Card>
      <Card title="Backup of your settings" subtitle={mode.live ? 'Layouts, themes and these settings, kept on the gateway.' : 'Layouts, themes and these settings, kept in this browser.'}>
        <div class="c-row">
          <Button onclick={exportUi}>{#snippet icon()}<Download />{/snippet}Export</Button>
          <label class="filebtn"><Upload size={16} />Import…<input type="file" accept="application/json" aria-label="Import settings from a file" onchange={importUi} /></label>
        </div>
      </Card>
    </div>
  </div>

  <Card title="Custom CSS" subtitle="It can't load anything from other sites.">
    <textarea bind:value={settings.customCss} spellcheck="false" placeholder={'/* e.g. */\n.cell { border-radius: 4px; }'} aria-label="Custom CSS"></textarea>
  </Card>

  <Card title="About">
    <dl class="c-facts">
      <div><dt>Web panel</dt><dd class="mono">{uiVersion}</dd></div>
      <div><dt>Gateway</dt><dd class="mono">{mode.live ? mode.version || 'unknown' : 'none (demo data)'}</dd></div>
      <div><dt>Agent on {mode.server}</dt><dd class="mono">{mode.live ? live.agentVersion || 'no report yet' : 'none (demo data)'}</dd></div>
      <div><dt>Times shown in</dt><dd title="The gateway sets the zone (CIRRUS_TZ)">{mode.tz} ({tzLabel()})</dd></div>
      <div><dt>Licence</dt><dd>GNU AGPL 3.0 or later</dd></div>
    </dl>
    {#if mismatch}
      <p class="c-note c-warn"><TriangleAlert />These versions differ. Install the same release everywhere.</p>
    {/if}
    {#if live.agentTooOld || live.gatewayTooOld}
      <p class="c-note c-warn"><TriangleAlert />{live.agentTooOld ? `${mode.server} runs an older CirrusUX than the gateway` : `${mode.gateway} runs an older CirrusUX than ${mode.server}`}, so changes are off. Upgrade it on the Updates page or run <code>sudo cirrusux-setup upgrade</code> there.</p>
    {/if}
  </Card>
</div>

<style>
  .opts { display: flex; gap: 28px; flex-wrap: wrap; }
  .pol { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 8px; }
  .pol li { display: flex; align-items: center; gap: 10px; }
  .pol li > :global(svg) { color: var(--ok); }
  .pol .off, .pol .off > :global(svg) { color: var(--text-muted); }
  .themes { display: grid; grid-template-columns: repeat(auto-fill, minmax(130px, 1fr)); gap: var(--space-3); }
  .theme { display: flex; flex-direction: column; gap: 6px; padding: 6px; border-radius: var(--radius); border: 1.5px solid var(--border); background: transparent; text-align: left; }
  .theme:hover { border-color: var(--border-strong); }
  .theme.on { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
  .pvw { height: 78px; display: block; }
  .tn { display: flex; align-items: center; gap: 6px; font-weight: 600; font-size: 0.9rem; padding: 0 4px; }
  .tn :global(svg) { color: var(--accent); }
  .ts { font-size: 0.75rem; padding: 0 4px 4px; text-transform: capitalize; }
  .pair { display: flex; gap: var(--space-4); margin-top: var(--space-3); flex-wrap: wrap; }
  .pair label { display: flex; align-items: center; gap: 8px; font-size: 0.9rem; color: var(--text-muted); }
  select { height: 34px; padding: 0 8px; border-radius: var(--radius-sm); border: 1px solid var(--border-strong); background: var(--surface-2); }
  .sw { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  .swatch { width: 34px; height: 34px; border-radius: 50%; border: 0; background: var(--c); color: #0b0d12; display: grid; place-items: center; box-shadow: inset 0 0 0 1px rgb(255 255 255 / 0.15); }
  .swatch.on { box-shadow: 0 0 0 3px var(--bg), 0 0 0 5px var(--c); }
  .swatch.def { background: conic-gradient(var(--c) 0 50%, var(--surface-3) 0); }
  .custom { width: 34px; height: 34px; border-radius: 50%; overflow: hidden; border: 1px dashed var(--border-strong); position: relative; background: conic-gradient(red, yellow, lime, cyan, blue, magenta, red); cursor: pointer; }
  .custom input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  .adj { display: flex; gap: 8px; align-items: flex-start; margin-top: var(--space-3); font-size: 0.86rem; color: var(--warn); }
  .wps { display: grid; grid-template-columns: repeat(auto-fill, minmax(78px, 1fr)); gap: 8px; }
  .wp { height: 58px; border-radius: var(--radius-sm); border: 1.5px solid var(--border); background: var(--surface-2); color: var(--text-muted); font-size: 0.82rem; display: flex; align-items: center; justify-content: center; gap: 6px; cursor: pointer; position: relative; }
  .wp.on { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
  .wp input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  .range { display: grid; grid-template-columns: 3.5em 1fr 3.5em; align-items: center; gap: 10px; margin-top: var(--space-3); font-size: 0.88rem; color: var(--text-muted); }
  input[type='range'] { accent-color: var(--accent); }
  .filebtn { position: relative; display: inline-flex; align-items: center; gap: 8px; height: 36px; padding: 0 14px; border-radius: var(--radius-sm); background: var(--surface-2); border: 1px solid var(--border); font-weight: 550; font-size: 0.93rem; cursor: pointer; }
  .filebtn input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  textarea { width: 100%; min-height: 120px; padding: 10px; border-radius: var(--radius-sm); border: 1px solid var(--border-strong); background: var(--surface-2); font-family: var(--font-mono); font-size: 0.85rem; resize: vertical; }
</style>
