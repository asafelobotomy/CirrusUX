<script lang="ts">
  // A file's thumbnail once it is on screen; until then, and for files
  // without one, its icon.
  import { Play } from '../icons';
  import { mode } from '../api.svelte';
  import EntryIcon from './EntryIcon.svelte';
  import { mediaOf, thumbWay } from './media';
  import { thumb } from './thumbs';
  import type { Entry } from './files';
  let { entry, path, size = 17, small = false }: { entry: Entry; path: string; size?: number; small?: boolean } = $props();
  let src = $state('');
  let el = $state<HTMLElement>();
  let near = $state(false);
  // Too small to make out a film in, and films cost the most to look into.
  const wanted = $derived(mode.live && thumbWay(entry) !== '' && !(small && mediaOf(entry) === 'video'));
  const key = $derived(`${path}\n${entry.modified}\n${entry.size}`);

  $effect(() => {
    if (!wanted || !el) return;
    const io = new IntersectionObserver(([x]) => (near = x.isIntersecting), { rootMargin: '200px' });
    io.observe(el);
    return () => io.disconnect();
  });
  $effect(() => {
    void key;
    src = '';
  });
  $effect(() => {
    void key;
    if (!wanted || !near) return;
    const stop = new AbortController();
    void thumb(path, entry, stop.signal).then((s) => { if (!stop.signal.aborted) src = s; });
    return () => stop.abort();
  });
</script>

<span class="box" class:small bind:this={el}>
  {#if src}<img {src} alt="" onerror={() => (src = '')} />{#if mediaOf(entry) === 'video'}<i><Play size={14} /></i>{/if}
  {:else}<EntryIcon {entry} {size} />{/if}
</span>

<style>
  .box { position: relative; display: grid; place-items: center; width: 100%; aspect-ratio: 4 / 3; overflow: hidden; border-radius: 8px; }
  .small { flex: none; width: 30px; height: 30px; aspect-ratio: auto; border-radius: 6px; }
  img { width: 100%; height: 100%; object-fit: contain; }
  .small img { object-fit: cover; }
  i { position: absolute; right: 6px; bottom: 6px; display: grid; place-items: center; width: 24px; height: 24px; border-radius: 50%; background: rgb(0 0 0 / 0.6); color: #fff; }
</style>
