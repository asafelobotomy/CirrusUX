<script lang="ts">
  // The ⓘ after a title or label: what only some people need to read.
  // Warnings, errors and what an action does stay in view (docs/WORDING.md).
  import { Info } from '../icons';
  import { attachTip } from './tip';
  let { text, about }: { text: string; /** What it explains, for screen readers. */ about: string } = $props();
  let btn: HTMLButtonElement;
  let tip: HTMLElement;
  const id = $props.id();
  $effect(() => attachTip(btn, tip));
</script>

<span class="wrap">
  <button bind:this={btn} type="button" aria-label="About {about}" aria-describedby={id}><Info size={15} /></button>
  <span bind:this={tip} {id} class="c-tip" role="tooltip" popover="manual">{text}</span>
</span>

<style>
  .wrap { display: inline-flex; vertical-align: middle; font-weight: 400; letter-spacing: 0; }
  /* The mark is small; what can be hit around it is not. */
  button { position: relative; display: inline-grid; place-items: center; width: 22px; height: 22px; padding: 0; border: 0; border-radius: 50%; background: none; color: var(--text-muted); cursor: help; }
  button::after { content: ''; position: absolute; inset: -8px; }
  button:hover { color: var(--text); }
</style>
