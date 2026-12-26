<script lang="ts">
  // The one confirmation every change goes through: what will happen, the
  // command that does it, and how to take it back.
  import { mode } from '../api.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import { confirmState, runConfirmed } from '../state/ui.svelte';
  import { Check, Sparkles, TriangleAlert, Undo2 } from '../icons';

  let open = $state(false);
  let typed = $state('');

  $effect(() => {
    open = confirmState.current !== null;
    typed = '';
  });
  $effect(() => {
    if (!open) confirmState.current = null;
  });

  const c = $derived(confirmState.current);
  const blocked = $derived(!!c?.typed && typed.trim() !== c.typed);
  const forGood = $derived(!!c?.typed && !c.undo && !c.undoNote);
</script>

<Dialog bind:open label={c?.title ?? 'Confirm'} danger={forGood}>
  {#if c}
    {#if c.source === 'assistant'}
      <div class="from"><Badge tone="accent">{#snippet icon()}<Sparkles size={13} />{/snippet}Proposed by {mode.assistant.name}</Badge></div>
    {/if}
    <h2>{c.title}</h2>
    {#if forGood}<p class="forever">This can't be undone.</p>{/if}
    <p class="muted body">{c.body}</p>

    <div class="box">
      {#if c.will?.length}
        <span class="c-eyebrow">This will</span>
        <ul>{#each c.will as w}<li><Check size={16} />{w}</li>{/each}</ul>
      {/if}
      <div class="cmd"><span class="c-eyebrow">Runs</span><code>{c.command}</code></div>
      {#if c.undo}<div class="cmd"><span class="c-eyebrow">To undo</span><code>{c.undo}</code></div>{/if}
    </div>
    {#if c.preview}
      <details class="preview" open>
        <summary>Writes <code>{c.preview.file}</code></summary>
        <pre>{c.preview.content}</pre>
      </details>
    {/if}

    {#if c.typed}
      <label class="c-field typed">
        <span>Type <code>{c.typed}</code> to go on</span>
        <input class="c-input mono" bind:value={typed} autocomplete="off" autocapitalize="off" spellcheck="false" />
        <small>{Math.min(typed.trim().length, c.typed.length)} of {c.typed.length} characters</small>
      </label>
    {/if}

    {#if c.undo || c.undoNote}
      <p class="c-note note ok"><Undo2 />You can undo this. {c.undoNote ?? 'It is written down in Activity, with the way back.'}</p>
    {:else if !forGood}
      <p class="c-note note"><TriangleAlert />There is nothing to undo this with afterwards. It is written down in Activity.</p>
    {/if}

    <div class="row">
      <Button size="lg" onclick={() => (open = false)}>{forGood ? 'Keep it' : 'Cancel'}</Button>
      <Button size="lg" variant={c.danger ? 'danger' : 'primary'} disabled={blocked} onclick={runConfirmed}>{c.confirmLabel}</Button>
    </div>
  {/if}
</Dialog>

<style>
  .from { margin-bottom: var(--space-3); }
  h2 { font-size: 1.334rem; font-weight: 700; letter-spacing: -0.015em; text-wrap: balance; overflow-wrap: anywhere; }
  .forever { margin-top: 4px; color: var(--bad); font-weight: 600; font-size: 0.934rem; }
  .body { margin-top: var(--space-2); line-height: 1.5; text-wrap: pretty; }
  .box { margin-top: 18px; display: flex; flex-direction: column; gap: 10px; padding: var(--space-4); border-radius: 12px; background: var(--surface-2); border: 1px solid var(--border); }
  ul { list-style: none; margin: 0 0 6px; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  li { display: flex; gap: 10px; line-height: 1.45; overflow-wrap: anywhere; }
  li :global(svg) { flex: none; margin-top: 0.18em; color: var(--accent); }
  .cmd { display: grid; grid-template-columns: 72px minmax(0, 1fr); gap: 10px; align-items: baseline; }
  code { overflow-wrap: anywhere; font-size: 0.867rem; }
  .note { margin-top: var(--space-4); }
  .note.ok > :global(svg) { color: var(--ok); }
  .preview { margin-top: var(--space-3); border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
  .preview summary { padding: var(--space-3) var(--space-4); cursor: pointer; font-size: 0.9rem; }
  .preview pre { margin: 0; padding: var(--space-3) var(--space-4); border-top: 1px solid var(--border); max-height: 240px; overflow: auto; font-size: 0.8rem; line-height: 1.5; }
  .typed { margin-top: 18px; }
  .row { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 10px; margin-top: 24px; }
  @media (max-width: 639px) { .row { flex-direction: column-reverse; } .row > :global(.btn) { width: 100%; } .cmd { grid-template-columns: 1fr; gap: 2px; } }
</style>
