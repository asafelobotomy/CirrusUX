<script lang="ts">
  // One change: what, when, who, and Undo where there is one.
  import Button from '../components/Button.svelte';
  import IconTile from '../components/IconTile.svelte';
  import FullCommand from './FullCommand.svelte';
  import CodeText from '../git/CodeText.svelte';
  import { Undo2 } from '../icons';
  import { mode } from '../api.svelte';
  import { confirmUndo } from '../state/actions';
  import { live } from '../state/live.svelte';
  import { toast } from '../state/ui.svelte';
  import { fmtDay, fmtTime, localMidnight, now } from '../time.svelte';
  import { iconFor, undoable, whoName } from './words';

  let { entry, full = false }: { entry: (typeof live.changelog)[number]; full?: boolean } = $props();
  const day = $derived.by(() => {
    const today = localMidnight(now()).getTime();
    const at = localMidnight(entry.at).getTime();
    return at === today ? 'today' : at >= today - 25 * 3600_000 && at < today ? 'yesterday' : fmtDay(entry.at);
  });
  const look = $derived(iconFor(entry.what, entry.result));

  function undo() {
    if (mode.live && entry.undoAction) confirmUndo(entry.undoAction);
    else toast('With a server behind it, Undo asks first and then runs', 'info');
  }
</script>

<li>
  {#if full}{@const Icon = look.icon}<IconTile tone={look.tone}><Icon /></IconTile>{/if}
  <div class="c-item">
    <span><CodeText text={entry.what} /></span>
    <span><span class="mono num">{fmtTime(entry.at)}</span>{full ? '' : ` · ${day}`} · {whoName(entry.who, entry.what)}{full && (entry.result || entry.job) ? ` · ${entry.result || 'no end seen yet'}` : ''}{full && entry.undo ? ` · to undo: ${entry.undo}` : ''}</span>
  </div>
  {#if full && mode.live && entry.full && entry.id}<FullCommand id={entry.id} />{/if}
  {#if undoable(entry)}<Button size="sm" variant="ghost" label={mode.live ? 'Undo…' : 'Undo'} title={entry.undo} onclick={undo}>{#snippet icon()}<Undo2 />{/snippet}</Button>{/if}
</li>
