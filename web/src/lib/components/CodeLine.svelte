<script lang="ts">
  // One line to copy: a command, an address, a key.
  import { toast } from '../state/ui.svelte';
  import { Check, Copy } from '../icons';
  let { text, label = 'Copy', wrap = false }: { text: string; label?: string; wrap?: boolean } = $props();
  let done = $state(false);

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(text);
      done = true;
      setTimeout(() => (done = false), 1500);
    } catch {
      toast("Couldn't copy. Select the text instead", 'warn');
    }
  }
</script>

<div class="line">
  <code class:wrap>{text}</code>
  <button type="button" onclick={copy} aria-label={done ? 'Copied' : label} title={label}>{#if done}<Check size={15} />{:else}<Copy size={15} />{/if}</button>
</div>

<style>
  .line { display: flex; align-items: center; gap: 8px; padding: 4px 6px 4px 14px; border-radius: var(--radius-sm); background: var(--bg); border: 1px solid var(--border); min-width: 0; }
  code { flex: 1; min-width: 0; overflow: auto; white-space: nowrap; scrollbar-width: none; padding: 5px 0; font-size: 0.867rem; }
  code.wrap { white-space: pre-wrap; overflow-wrap: anywhere; }
  button { flex: none; display: inline-flex; padding: 7px; border: 0; background: none; color: var(--text-muted); border-radius: 8px; }
  button:hover { color: var(--text); background: var(--hover); }
</style>
