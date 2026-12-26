<script lang="ts">
  // A name being changed where it stands. Enter, or leaving it, saves; Esc
  // doesn't.
  import { nameProblem } from './files';
  let { name, taken, folder, done }: { name: string; taken: string[]; folder: boolean; done: (to: string) => void } = $props();
  // svelte-ignore state_referenced_locally -- it starts as the name it had
  let to = $state(name);
  let over = false;
  const problem = $derived(to.trim() === name ? '' : nameProblem(to.trim(), taken));
  const id = $props.id();
  function end(save: boolean): void {
    if (over) return;
    over = true;
    done(save && !problem ? to.trim() : name);
  }
  function start(el: HTMLInputElement): void {
    el.focus();
    // The name without its ending, which is what usually changes.
    const dot = folder ? -1 : name.lastIndexOf('.');
    el.setSelectionRange(0, dot > 0 ? dot : name.length);
  }
  function keys(e: KeyboardEvent): void {
    e.stopPropagation();
    if (e.key === 'Escape') { e.preventDefault(); end(false); }
    if (e.key === 'Enter' && !e.isComposing) { e.preventDefault(); if (!problem) end(true); }
  }
</script>

<span class="edit">
  <input class="c-input" bind:value={to} {@attach start} onkeydown={keys} onblur={() => end(true)} aria-label="New name for {name}" aria-invalid={!!problem} aria-describedby={problem ? id : undefined} autocomplete="off" autocapitalize="off" spellcheck="false" />
  {#if problem}<small {id} class="c-warn" role="alert">{problem}</small>{/if}
</span>

<style>
  .edit { flex: 1; display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  input { width: 100%; min-height: 32px; padding: 4px 8px; font-weight: 500; }
  small { font-weight: 400; }
</style>
