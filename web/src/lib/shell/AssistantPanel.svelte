<script lang="ts">
  import { tick } from 'svelte';
  import { fly, fade } from 'svelte/transition';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { chat, askAssistant, suggestions, lookedAt, REPORT_TOOL, toolName } from '../state/assistant.svelte';
  import { ui, assistantModal } from '../state/ui.svelte';
  import { mode, sleeps } from '../api.svelte';
  import { CornerDownLeft, Database, Sparkles, X } from '../icons';

  let q = $state('');
  let input = $state<HTMLInputElement>();
  let scroller = $state<HTMLElement>();
  const starters = $derived(suggestions());

  function submit(text = q) {
    if (!text.trim() || chat.thinking) return;
    askAssistant(text.trim());
    q = '';
  }

  // Below 1100px the panel covers the page, so it is a modal: App.svelte makes
  // the page behind it inert (see assistantModal). Wider, it sits beside the page.
  const modal = $derived(assistantModal());

  function onKeydown(e: KeyboardEvent) {
    if (!ui.assistantOpen || e.key !== 'Escape') return;
    // A confirmation opened from a suggestion is on top: it handles its own keys.
    if (document.querySelector('dialog[open]')) return;
    e.preventDefault();
    ui.assistantOpen = false;
  }

  // Focus moves in when it opens and goes back to where it was when it closes.
  $effect(() => {
    if (!ui.assistantOpen) return;
    const before = document.activeElement as HTMLElement | null;
    queueMicrotask(() => input?.focus());
    // Wait a tick: the page behind is still inert until this update lands.
    return () => void tick().then(() => before?.isConnected && before.focus());
  });

  $effect(() => {
    chat.messages.length; chat.thinking;
    queueMicrotask(() => scroller?.scrollTo({ top: scroller.scrollHeight, behavior: 'smooth' }));
  });
</script>

<svelte:window onkeydown={onKeydown} />

{#if ui.assistantOpen}
  <div class="scrim" transition:fade={{ duration: 150 }} onclick={() => (ui.assistantOpen = false)} aria-hidden="true"></div>
  <aside class="panel" role={modal ? 'dialog' : 'complementary'} aria-modal={modal ? 'true' : undefined} transition:fly={{ x: 40, duration: 220 }} aria-label="Assistant">
    <header>
      <h2 class="title"><Sparkles size={17} />{mode.assistant.name}</h2>
      <a class="full" href="#/chat" onclick={() => (ui.assistantOpen = false)}>Open chat</a>
      <Button variant="ghost" size="sm" label="Close" aria-label="Close {mode.assistant.name}" onclick={() => (ui.assistantOpen = false)}>{#snippet icon()}<X />{/snippet}</Button>
    </header>

    <div class="msgs" bind:this={scroller} aria-live="polite">
      {#if !chat.messages.length}
        <div class="intro">
          <IconTile size={44}><Sparkles /></IconTile>
          <h3>Ask about {mode.server}</h3>
          <p class="muted">Answers come from the last report{sleeps() ? ", so asking doesn't wake the server" : ''}. Nothing runs until you confirm it.</p>
          <div class="sugg">
            {#each starters as s}<button onclick={() => submit(s)}>{s}</button>{/each}
          </div>
        </div>
      {/if}
      {#each chat.messages as m}
        <div class="msg {m.role}">
          <p class:c-bad={m.error}>{m.text}</p>
          {#if m.role === 'assistant' && (m.tools?.length || m.cached)}
            <div class="meta">
              {#if lookedAt(m.tools).length}<span class="c-eyebrow">Looked at</span>{#each lookedAt(m.tools) as t (t)}<Badge>{toolName(t)}</Badge>{/each}{/if}
              {#if m.tools?.includes(REPORT_TOOL)}<a class="c-small" href="#/logs/reports">Bug report in Logs</a>{/if}
              {#if m.cached}<Badge tone="sleep">{#snippet icon()}<Database />{/snippet}From the last report</Badge>{/if}
            </div>
          {/if}
          {#if m.proposal}
            <div class="prop">
              <strong>{m.proposal.label}</strong>
              <div class="c-row">
                <Button size="sm" variant="primary" onclick={() => m.proposal?.run()}>Review…</Button>
                <Button size="sm" variant="ghost" onclick={() => (m.proposal = undefined)}>Not now</Button>
              </div>
            </div>
          {/if}
        </div>
      {/each}
      {#if chat.thinking}<div class="msg assistant typing" aria-label="{mode.assistant.name} is thinking"><span></span><span></span><span></span></div>{/if}
    </div>

    <form onsubmit={(e) => { e.preventDefault(); submit(); }}>
      <input bind:this={input} bind:value={q} placeholder="Ask about {mode.server}" aria-label="Ask about {mode.server}" />
      <button class="send" aria-label="Send" title="Send" type="submit" disabled={!q.trim() || chat.thinking}><CornerDownLeft size={16} /></button>
    </form>
    <p class="policy">Passwords and keys are masked; for a hosted model, everything is. Nothing here is saved.</p>
  </aside>
{/if}

<style>
  .scrim { position: fixed; inset: 0; z-index: 39; background: rgb(0 0 0 / 0.25); }
  @media (min-width: 1100px) { .scrim { display: none; } }
  .panel {
    position: fixed; z-index: 40; top: 0; right: 0; bottom: 0; width: min(420px, 100vw);
    display: flex; flex-direction: column;
    background: var(--surface); border-left: 1px solid var(--border-strong);
    box-shadow: -30px 0 80px -40px rgb(0 0 0 / 0.6);
  }
  header { display: flex; align-items: center; justify-content: space-between; padding: 12px 12px 12px 18px; border-bottom: 1px solid var(--border); }
  .title { display: inline-flex; align-items: center; gap: 10px; font-size: 1rem; font-weight: 600; }
  .title > :global(svg) { color: var(--accent); }
  .full { margin-left: auto; margin-right: 6px; font-size: 0.834rem; font-weight: 600; }
  .msgs { flex: 1; overflow: auto; padding: 18px; display: flex; flex-direction: column; gap: 14px; }
  .intro { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; }
  .intro h3 { font-size: 1.134rem; font-weight: 600; }
  .sugg { display: flex; flex-direction: column; gap: 6px; width: 100%; margin-top: 8px; }
  .sugg button { text-align: left; border: 1px solid var(--border); background: var(--surface-2); padding: 9px 12px; border-radius: var(--radius-sm); font-size: 0.88rem; color: var(--text-muted); }
  .sugg button:hover { border-color: var(--accent-line); color: var(--text); }
  .msg { display: flex; flex-direction: column; gap: 10px; font-size: 0.967rem; line-height: 1.5; }
  .msg p { white-space: pre-wrap; overflow-wrap: anywhere; }
  .msg.user { align-self: flex-end; max-width: 88%; background: var(--accent-soft); padding: 9px 13px; border-radius: 14px 14px 4px 14px; }
  .meta { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .prop { display: flex; flex-direction: column; gap: 12px; padding: 14px; border-radius: var(--radius); border: 1px solid var(--border-strong); background: var(--surface-2); }
  .msg.typing { flex-direction: row; gap: 4px; padding: 14px 16px; }
  .typing span { width: 6px; height: 6px; border-radius: 50%; background: var(--text-faint); animation: b 1s infinite ease-in-out; }
  .typing span:nth-child(2) { animation-delay: 0.15s; } .typing span:nth-child(3) { animation-delay: 0.3s; }
  @keyframes b { 0%, 80%, 100% { opacity: 0.3; transform: translateY(0); } 40% { opacity: 1; transform: translateY(-3px); } }
  form { display: flex; align-items: center; gap: 6px; margin: 12px 16px 0; padding: 4px; border-radius: var(--radius); border: 1px solid var(--border-strong); background: var(--bg); }
  form:focus-within { outline: 2px solid var(--accent); outline-offset: 1px; }
  form input { flex: 1; min-width: 0; height: 36px; padding: 0 10px; border: 0; background: none; outline: none; color: var(--text); font: inherit; }
  .send { display: grid; place-items: center; width: 34px; height: 34px; padding: 0; border: 0; border-radius: var(--radius-sm); background: var(--accent); color: var(--on-accent); }
  .send:disabled { opacity: 0.5; }
  .policy { padding: 8px 16px calc(14px + env(safe-area-inset-bottom)); font-size: 0.834rem; line-height: 1.45; color: var(--text-faint); }
</style>
