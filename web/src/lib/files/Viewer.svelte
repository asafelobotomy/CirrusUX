<script lang="ts">
  // Shows a picture, or plays a film or music, without downloading it first.
  // The arrows go through the others in the folder.
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import { fmtBytes } from '../format';
  import { ChevronLeft, ChevronRight, Download, Music, X } from '../icons';
  import { join, type Entry } from './files';
  import { mediaOf, viewURL } from './media';
  let { at = $bindable(''), dir, list, download }: { /** The open file's name, or ''. */ at: string; dir: string; list: Entry[]; download: (e: Entry) => void } = $props();
  const shown = $derived(list.filter((e) => mediaOf(e)));
  const i = $derived(shown.findIndex((e) => e.name === at));
  const e = $derived(i < 0 ? null : shown[i]);
  const kind = $derived(e ? mediaOf(e) : '');
  const src = $derived(e ? viewURL(join(dir, e.name)) : '');
  let failed = $state(false);
  let loading = $state(true);
  $effect(() => { void src; failed = false; loading = true; });
  const go = (by: number) => { const n = shown[i + by]; if (n) at = n.name; };
  function key(ev: KeyboardEvent): void {
    // In a player the arrows skip through what is playing.
    if (!e || ev.altKey || ev.ctrlKey || ev.metaKey || (ev.target as Element).closest?.('video, audio')) return;
    if (ev.key === 'ArrowLeft') go(-1);
    else if (ev.key === 'ArrowRight') go(1);
    else return;
    ev.preventDefault();
  }
  // Taking a player off the page doesn't stop it loading by itself.
  const letGo = (el: HTMLMediaElement) => () => { el.pause(); el.removeAttribute('src'); el.load(); };
  const broke = () => { failed = true; loading = false; };
</script>

<svelte:window onkeydown={key} />
<Dialog bind:open={() => !!e, (v) => { if (!v) at = ''; }} label={e?.name ?? 'File'} full>
  {#if e}
    <div class="v">
      <header>
        <div class="c-item c-grow"><strong class="c-trim">{e.name}</strong><span>{fmtBytes(e.size, true, true)}{shown.length > 1 ? ` · ${i + 1} of ${shown.length}` : ''}</span></div>
        <Button variant="ghost" aria-label="Previous" title="Previous" disabled={i === 0} onclick={() => go(-1)}>{#snippet icon()}<ChevronLeft />{/snippet}</Button>
        <Button variant="ghost" aria-label="Next" title="Next" disabled={i === shown.length - 1} onclick={() => go(1)}>{#snippet icon()}<ChevronRight />{/snippet}</Button>
        <Button variant="ghost" aria-label="Download" title="Download" onclick={() => download(e)}>{#snippet icon()}<Download />{/snippet}</Button>
        <Button variant="ghost" aria-label="Close" title="Close" onclick={() => (at = '')}>{#snippet icon()}<X />{/snippet}</Button>
      </header>
      <div class="stage">
        {#if failed}
          <div class="no" role="alert"><p>This browser can't {kind === 'picture' ? 'show' : 'play'} {e.name}.</p><p class="c-small muted">The file may still be fine. Download it to open it in another app.</p></div>
        {:else}
          {#key src}
            {#if kind === 'picture'}<img {src} alt={e.name} onload={() => (loading = false)} onerror={broke} />
            {:else if kind === 'video'}
              <!-- svelte-ignore a11y_media_has_caption -- these are the person's own files -->
              <video {src} controls autoplay playsinline onloadeddata={(ev) => { loading = false; if (!ev.currentTarget.videoWidth) broke(); }} onerror={broke} {@attach letGo}></video>
            {:else}<div class="music"><Music size={56} /><audio {src} controls autoplay onloadeddata={() => (loading = false)} onerror={broke} {@attach letGo}></audio></div>{/if}
          {/key}
          {#if loading}<p class="wait muted" role="status">Loading…</p>{/if}
        {/if}
      </div>
    </div>
  {/if}
</Dialog>

<style>
  .v { display: flex; flex-direction: column; gap: 12px; height: 100%; }
  header { display: flex; align-items: center; gap: 4px; min-width: 0; }
  header .c-item { min-width: 0; }
  .stage { position: relative; flex: 1; min-height: 0; display: grid; place-items: center; border-radius: 12px; background: var(--bg); overflow: hidden; }
  img, video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
  .music { display: flex; flex-direction: column; align-items: center; gap: 24px; width: min(520px, 90%); color: var(--text-muted); }
  audio { width: 100%; }
  .no { padding: 24px; text-align: center; display: grid; gap: 6px; overflow-wrap: anywhere; }
  .wait { position: absolute; bottom: 14px; pointer-events: none; }
</style>
