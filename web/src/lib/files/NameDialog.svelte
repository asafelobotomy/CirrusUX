<script lang="ts">
  // Asks for one name: a new folder's, or a new one for something.
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import { nameProblem } from './files';
  let { open = $bindable(false), title, start = '', taken, label, done }: { open?: boolean; title: string; start?: string; taken: string[]; label: string; done: (name: string) => void } = $props();
  let name = $state('');
  $effect(() => { if (open) name = start; });
  const problem = $derived(name === start ? '' : nameProblem(name.trim(), taken));
  function focus(el: HTMLInputElement): void {
    el.focus();
    // The name without its ending, which is what usually changes.
    const dot = start.lastIndexOf('.');
    requestAnimationFrame(() => el.setSelectionRange(0, dot > 0 ? dot : start.length));
  }
</script>

<Dialog bind:open label={title}>
  <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (!name.trim() || problem || name === start) return; open = false; done(name.trim()); }}>
    <h2>{title}</h2>
    <label class="c-field">Name<input class="c-input" bind:value={name} {@attach focus} autocomplete="off" spellcheck="false" aria-invalid={!!problem} />{#if problem && name}<small class="c-warn">{problem}</small>{/if}</label>
    <div class="c-end end"><Button onclick={() => (open = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!name.trim() || !!problem || name === start}>{label}</Button></div>
  </form>
</Dialog>

<style>
  .end { justify-content: flex-end; }
</style>
