<script lang="ts">
  import { Archive, File, FileCode, FileText, Film, Folder, Image, Music } from '../icons';
  import { kindOf, type Entry } from './files';
  let { entry, size = 17 }: { entry: Pick<Entry, 'name' | 'type'>; size?: number } = $props();
  const ICONS = { folder: Folder, video: Film, audio: Music, picture: Image, text: FileText, code: FileCode, archive: Archive, file: File };
  const kind = $derived(kindOf(entry));
  const Icon = $derived(ICONS[kind]);
</script>

<span class={kind} aria-hidden="true"><Icon {size} /></span>

<style>
  span { display: inline-flex; flex: none; color: var(--text-muted); }
  .folder { color: var(--accent); }
</style>
