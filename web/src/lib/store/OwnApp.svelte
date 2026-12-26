<script lang="ts">
  // An image no catalogue has: described here, looked over on the app's page
  // (AppPage, with the exact file), then sent. #/apps/new, or #/apps/new/<id>
  // to edit one that's installed.
  import Button from '../components/Button.svelte';
  import Card from '../components/Card.svelte';
  import PageHead from '../components/PageHead.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Toggle from '../components/Toggle.svelte';
  import * as Icons from '../icons';
  import AppPage from './AppPage.svelte';
  import { api, can, mode } from '../api.svelte';
  import { OWN, type CatalogueApp } from '../catalogue';
  import { appSub } from '../state/cirrusstore.svelte';
  import { isInstalled, runningJob, store } from '../state/store.svelte';
  import { go, ui } from '../state/ui.svelte';
  import { useCrumbs } from '../shell/crumbs.svelte';
  import { definitionFrom, definitionOf, emptyForm, formFrom, readDefinition, slug, splitImage } from './own';

  const id = $derived(ui.sub.startsWith('new/') ? decodeURIComponent(ui.sub.slice(4)) : '');
  const base = $derived(id ? store.catalogue.find((a) => a.id === id && a.source === OWN) : undefined);
  useCrumbs(() => [{ label: base ? `Edit ${base.name}` : 'Your own image' }]);

  let form = $state(emptyForm());
  let text = $state('');
  let how = $state<'form' | 'text'>('form');
  let busy = $state(false);
  let error = $state('');
  let draft = $state.raw<CatalogueApp | null>(null);

  // The catalogue may arrive after the page: fill the form in once.
  let filled = false;
  $effect(() => {
    if (!base || filled) return;
    filled = true;
    const f = formFrom(base);
    if (f) form = f;
    else how = 'text';
    text = JSON.stringify(definitionOf(base), null, 2);
  });

  // Sent and done: on to the app's own page.
  const was = $derived(!!draft && store.jobs.some((j) => j.app === draft?.id && j.state === 'done' && !before.includes(j.id)));
  let before: string[] = [];
  $effect(() => {
    if (draft && was && isInstalled(draft.id) && !runningJob(draft.id) && store.catalogue.some((a) => a.id === draft?.id && a.source === OWN)) go('apps', appSub(draft.id, OWN));
  });

  function review(app: CatalogueApp): void {
    if (base && app.id !== base.id) return void (error = `Keep the id ${base.id}. Another id is another app.`);
    if (!base && isInstalled(app.id)) return void (error = `An app with the id ${app.id} is installed already. Pick another name.`);
    before = store.jobs.map((j) => j.id);
    draft = app;
  }

  async function next(e: Event): Promise<void> {
    e.preventDefault();
    error = '';
    if (how === 'text') {
      const r = readDefinition(text);
      return r.app ? review(r.app) : void (error = r.error ?? '');
    }
    if (!base && slug(form.name).length < 2) return void (error = 'Give it a name with at least two letters.');
    busy = true;
    try {
      // The digest now, so what runs is exactly what is confirmed.
      const same = base && base.image === form.image.trim() && base.tag === form.tag.trim();
      const pin = same ? { image: base.image, digest: base.digest }
        : mode.live ? await api<{ image: string; digest: string }>('/api/apps/pin', { method: 'POST', body: JSON.stringify({ image: form.image.trim(), tag: form.tag.trim() }) })
          : { image: form.image.trim(), digest: `sha256:${'a'.repeat(64)}` };
      review(definitionFrom($state.snapshot(form), pin.image, pin.digest, base));
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }

  // "nginx:1.31" in the image field is an image and its version.
  function pasted(): void {
    const s = splitImage(form.image);
    if (s.tag) Object.assign(form, s);
  }
</script>

{#if draft}
  <div class="back"><Button size="sm" variant="ghost" onclick={() => (draft = null)}>{#snippet icon()}<Icons.ArrowLeft />{/snippet}Back to editing</Button></div>
  <AppPage {draft} />
{:else}
  <div class="c-page">
    <PageHead title={base ? `Edit ${base.name}` : 'Your own image'} lede={base ? 'It restarts with the changes. Its files stay.' : `Run an image CirrusStore doesn't have.`} />
    {#if !can('apps', 'all') || !store.host?.ownApps}
      <Card title="Not switched on"><p class="muted">{mode.server} takes images of your own only when its root allows them. Set <code>APPS_OWN=yes</code> in <code>/etc/cirrusux/host.env</code> there, then run <code>sudo cirrusux-setup apply apps</code>.</p></Card>
    {:else}
      <form onsubmit={next}>
        <Card title={how === 'form' ? 'The app' : 'Its definition'}>
          {#snippet actions()}<Segmented label="How to describe it" bind:value={how} options={[{ value: 'form', label: 'Form' }, { value: 'text', label: 'Definition' }]} />{/snippet}
          {#if how === 'text'}
            <label class="c-field">Definition<textarea class="c-input mono" rows="18" bind:value={text} spellcheck="false" required></textarea>
              <small>JSON, as CirrusStore's apps are written. It can hold several containers. <a href="https://github.com/asafelobotomy/CirrusUX/blob/main/docs/APPS.md#your-own-images" target="_blank" rel="noopener noreferrer">How to write one</a></small></label>
          {:else}
            <div class="c-grid" style:--min="240px">
              <label class="c-field">Name<input class="c-input" bind:value={form.name} maxlength="40" required /></label>
              <label class="c-field">Image<input class="c-input mono" bind:value={form.image} onchange={pasted} placeholder="ghcr.io/owner/app" spellcheck="false" autocapitalize="none" required /></label>
              <label class="c-field">Version<input class="c-input mono" bind:value={form.tag} placeholder="1.4.2" spellcheck="false" autocapitalize="none" required /><small>An exact one. Not <code>latest</code>.</small></label>
              <label class="c-field">Port inside the container<input class="c-input mono" type="number" min="1" max="65535" bind:value={form.port} required /><small>Its web page. You pick the port on {mode.server} next.</small></label>
            </div>
            <Toggle bind:checked={form.https} label="Its page uses https" />
            <Toggle bind:checked={form.runAsUser} label="Run as the apps' user" hint="Safer, but some images need to start as root in their container." />

            <fieldset><legend>Folders</legend>
              {#each form.folders as f, i}
                <div class="row">
                  <label class="c-field">Path inside the container<input class="c-input mono" bind:value={f.path} placeholder="/data" spellcheck="false" required /></label>
                  <label class="c-field">What it holds<select class="c-input" bind:value={f.kind} disabled={!!f.name}><option value="own">The app's own files</option><option value="media">A media folder of yours</option></select></label>
                  {#if f.kind === 'media'}<label class="c-field">The app may<select class="c-input" bind:value={f.writable}><option value={false}>Only read it</option><option value={true}>Change its files</option></select></label>{/if}
                  <Button size="sm" variant="ghost" onclick={() => form.folders.splice(i, 1)} aria-label="Remove this folder">{#snippet icon()}<Icons.X />{/snippet}</Button>
                </div>
              {/each}
              <div><Button size="sm" onclick={() => form.folders.push({ path: '', kind: 'own', writable: false })}>{#snippet icon()}<Icons.Plus />{/snippet}Add folder</Button></div>
              <p class="c-small faint">Files anywhere else are lost when the app restarts on a new version.</p>
            </fieldset>

            <fieldset><legend>Settings</legend>
              {#each form.env as v, i}
                <div class="row">
                  <label class="c-field">Name<input class="c-input mono" bind:value={v.name} placeholder="TZ" pattern="[A-Z_][A-Z0-9_]*" title="Capital letters, digits and _" spellcheck="false" autocapitalize="characters" required /></label>
                  <label class="c-field wide">Value<input class="c-input mono" bind:value={v.value} spellcheck="false" autocapitalize="none" required /></label>
                  <Button size="sm" variant="ghost" onclick={() => form.env.splice(i, 1)} aria-label="Remove this setting">{#snippet icon()}<Icons.X />{/snippet}</Button>
                </div>
              {/each}
              <div><Button size="sm" onclick={() => form.env.push({ name: '', value: '' })}>{#snippet icon()}<Icons.Plus />{/snippet}Add setting</Button></div>
              <p class="c-small faint">Values show in this panel. For a password the app only needs to have, write <code>{'{{secret:password}}'}</code>: {mode.server} makes one and keeps it.</p>
            </fieldset>
          {/if}
          {#if error}<p class="c-note c-bad" role="alert"><Icons.TriangleAlert />{error}</p>{/if}
          <div><Button type="submit" variant="primary" disabled={busy}>{busy ? 'Looking the version up…' : 'Continue'}</Button></div>
        </Card>
      </form>
    {/if}
  </div>
{/if}

<style>
  .back { margin-bottom: 10px; }
  fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 12px; }
  legend { font-weight: 600; padding: 0; margin-bottom: 8px; }
  .row { display: flex; flex-wrap: wrap; gap: 12px; align-items: end; }
  .row .c-field { flex: 1 1 200px; }
  .row .wide { flex-grow: 2; }
</style>
