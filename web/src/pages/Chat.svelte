<script lang="ts">
  // The chat: saved conversations beside the open one. Answers arrive as
  // they are written, from a model the owner set up (docs/CHAT.md).
  import { tick, untrack } from 'svelte';
  import Button from '../lib/components/Button.svelte';
  import Badge from '../lib/components/Badge.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import Drawer from '../lib/components/Drawer.svelte';
  import ChatList from '../lib/chat/ChatList.svelte';
  import Message from '../lib/chat/Message.svelte';
  import { chats, loadChats, modelNow, openChat, sendMessage, setModel, stopAnswer } from '../lib/state/chat.svelte';
  import { suggestions } from '../lib/state/assistant.svelte';
  import { go, ui } from '../lib/state/ui.svelte';
  import { isOwner, mode } from '../lib/api.svelte';
  import { ArrowUp, Cloud, Cpu, List, Lock, Sparkles, Square } from '../lib/icons';

  let draft = $state('');
  let editing = $state<number | null>(null);
  let listOpen = $state(false);
  let box = $state<HTMLTextAreaElement>();
  let scroller = $state<HTMLElement>();
  /** Follow the answer down, unless the person scrolled up to read. */
  let follow = true;

  $effect(() => void loadChats());
  // Only the address decides which conversation is open.
  $effect(() => {
    const id = ui.sub.split('/')[0];
    untrack(() => void openChat(id));
  });

  const narrow = $derived(ui.device !== 'desktop');
  const model = $derived(modelNow());
  const msgs = $derived(chats.current?.messages ?? []);
  const lastOf = (role: string): number => msgs.map((m) => m.role).lastIndexOf(role as 'user');
  const lastAnswer = $derived(lastOf('assistant'));
  const spent = $derived(chats.budget.limit ? chats.budget.used / chats.budget.limit : 0);
  const starters = $derived([...suggestions().slice(0, 3), 'Explain what a reverse proxy does']);

  $effect(() => {
    msgs.length; chats.writing.text; chats.writing.thinking;
    if (follow) void tick().then(() => scroller?.scrollTo({ top: scroller.scrollHeight }));
  });

  function grow() {
    if (!box) return;
    box.style.height = 'auto';
    box.style.height = `${Math.min(box.scrollHeight, 220)}px`;
  }

  async function submit(text = draft) {
    if (!text.trim() || chats.busy || !model) return;
    const from = editing ?? undefined;
    draft = '';
    editing = null;
    follow = true;
    void tick().then(grow);
    await sendMessage(text, from);
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && ui.device !== 'phone') {
      e.preventDefault();
      void submit();
    } else if (e.key === 'Escape' && editing !== null) {
      editing = null;
      draft = '';
    }
  }

  function edit(i: number) {
    editing = i;
    draft = msgs[i].text;
    void tick().then(() => { grow(); box?.focus(); });
  }

  /** Asks again from the message the latest answer was to. */
  function retry() {
    const i = lastOf('user');
    if (i < 0) return;
    follow = true;
    void sendMessage(msgs[i].text, i);
  }
</script>

<div class="chat" class:narrow class:phone={ui.device === 'phone'}>
  {#if !narrow}<aside class="side"><ChatList /></aside>{/if}

  <section class="talk" aria-label="Conversation">
    <header>
      {#if narrow}<Button variant="ghost" size="sm" aria-label="Your conversations" onclick={() => (listOpen = true)}>{#snippet icon()}<List />{/snippet}</Button>{/if}
      <h1 class="c-trim">{chats.current?.title || 'New conversation'}</h1>
      {#if chats.models.length}
        <label class="pick">
          <span class="sr">Model</span>
          <select class="c-input" value={model ? `${model.conn}\n${model.model}` : ''} disabled={chats.busy}
            onchange={(e) => { const [conn, m] = e.currentTarget.value.split('\n'); void setModel({ conn, model: m }); }}>
            {#each chats.models as m (m.conn + m.model)}<option value={`${m.conn}\n${m.model}`}>{m.model} · {m.from}</option>{/each}
          </select>
        </label>
      {/if}
    </header>

    <div class="msgs" bind:this={scroller} aria-live="polite"
      onscroll={() => scroller && (follow = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 80)}>
      {#if !chats.loaded}
        <p class="muted">Loading…</p>
      {:else if !chats.models.length}
        <div class="intro">
          <IconTile size={48}><Sparkles /></IconTile>
          {#if chats.off}
            <h2>{mode.assistant.name} is switched off</h2>
            <p class="muted">A model is set up, but the panel's setting says nothing may be sent to it. An owner can change that by running setup again from Settings.</p>
          {:else}
            <h2>No model is set up yet</h2>
            <p class="muted">The chat needs a model to talk to: one running on your own hardware, such as Ollama, or a hosted service you have a key for.</p>
            {#if isOwner()}<Button variant="primary" onclick={() => go('models')}>Set up a model</Button>{:else}<p class="muted">The owner of this panel can add one.</p>{/if}
          {/if}
        </div>
      {:else if !msgs.length && !chats.busy}
        <div class="intro">
          <IconTile size={48}><Sparkles /></IconTile>
          <h2>Ask anything</h2>
          <p class="muted">A general question, or one about {mode.server}: it can look at the panel's last report, and it can suggest something to do. Nothing changes on the server until you confirm it.</p>
          <div class="sugg">{#each starters as s (s)}<button onclick={() => submit(s)}>{s}</button>{/each}</div>
        </div>
      {:else}
        {#each msgs as m, i (i)}
          <div class="row"><Message msg={m} last={i === lastAnswer && i === msgs.length - 1 && !chats.busy} onedit={m.role === 'user' && !chats.busy ? () => edit(i) : undefined} onretry={retry} /></div>
        {/each}
        {#if chats.busy}
          <div class="row"><Message writing thinking={chats.writing.thinking} msg={{ role: 'assistant', text: chats.writing.text, at: '', tools: chats.writing.tools }} /></div>
        {/if}
      {/if}
    </div>

    {#if chats.models.length}
      <form class="composer" class:editing={editing !== null} onsubmit={(e) => { e.preventDefault(); void submit(); }}>
        {#if editing !== null}<p class="c-small edit">Editing your message. Sending it replaces everything after it. <button type="button" class="c-link" onclick={() => { editing = null; draft = ''; }}>Cancel</button></p>{/if}
        <div class="field">
          <textarea bind:this={box} bind:value={draft} rows="1" maxlength="64000" placeholder="Ask anything" aria-label="Your message" oninput={grow} onkeydown={keys}></textarea>
          {#if chats.busy}
            <button class="send stop" type="button" aria-label="Stop the answer" title="Stop" onclick={stopAnswer}><Square size={14} /></button>
          {:else}
            <button class="send" type="submit" aria-label="Send" title="Send" disabled={!draft.trim()}><ArrowUp size={17} /></button>
          {/if}
        </div>
        <p class="where">
          {#if model?.local}
            <Badge tone="ok">{#snippet icon()}<Cpu />{/snippet}Stays on your network</Badge>
            <span>{model.from} runs this model. Only passwords and keys are masked.</span>
          {:else if model}
            <Badge tone="info">{#snippet icon()}<Cloud />{/snippet}Sent to {model.from}</Badge>
            <span>What it reads from {mode.server} is masked (addresses, paths, secrets). What you type is sent as written, but for passwords and keys.{#if spent >= 0.8} {Math.round(spent * 100)}% of today's budget is used.{/if}</span>
          {/if}
        </p>
      </form>
    {/if}
  </section>
</div>

{#if narrow}
  <Drawer bind:open={listOpen} title="Your conversations">
    {#snippet icon()}<Lock />{/snippet}
    <div class="drawer"><ChatList onpick={() => (listOpen = false)} /></div>
  </Drawer>
{/if}

<style>
  /* The page fills the window under the top bar; only the messages scroll. */
  .chat { display: grid; grid-template-columns: 264px minmax(0, 1fr); gap: 24px; height: calc(100dvh - 60px - 32px - 48px); min-height: 420px; }
  .chat.narrow { grid-template-columns: minmax(0, 1fr); height: calc(100dvh - 60px - 24px - 40px); }
  .chat.phone { height: calc(100dvh - 58px - 20px - 96px - env(safe-area-inset-bottom)); }
  .side { min-height: 0; padding-right: 20px; border-right: 1px solid var(--border); }
  .talk { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  header { display: flex; align-items: center; gap: 12px; padding-bottom: 14px; border-bottom: 1px solid var(--border); }
  h1 { flex: 1; font-size: 1.134rem; font-weight: 600; }
  .pick select { max-width: min(46vw, 320px); min-height: 34px; padding: 4px 10px; font-size: 0.867rem; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .msgs { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 22px; padding: 22px 4px 22px 0; }
  .msgs > :global(*) { width: 100%; max-width: 780px; margin-inline: auto; }
  .row { display: flex; flex-direction: column; flex: none; }
  .intro { display: flex; flex-direction: column; align-items: flex-start; gap: 12px; margin-block: auto; }
  .intro h2 { font-size: 1.334rem; font-weight: 700; letter-spacing: -0.015em; }
  .intro p { max-width: 56ch; line-height: 1.55; }
  .sugg { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr)); gap: 8px; width: 100%; margin-top: 6px; }
  .sugg button { text-align: left; border: 1px solid var(--border); background: var(--surface-2); padding: 11px 14px; border-radius: var(--radius-sm); font-size: 0.9rem; color: var(--text-muted); }
  .sugg button:hover { border-color: var(--accent-line); color: var(--text); }
  .composer { display: flex; flex-direction: column; gap: 8px; width: 100%; max-width: 780px; margin-inline: auto; }
  .field { display: flex; align-items: flex-end; gap: 6px; padding: 6px; border-radius: var(--radius); border: 1px solid var(--border-strong); background: var(--bg); }
  .field:focus-within { outline: 2px solid var(--accent); outline-offset: 1px; }
  .editing .field { border-color: var(--accent-line); }
  textarea { flex: 1; min-width: 0; resize: none; border: 0; outline: none; background: none; color: var(--text); font: inherit; line-height: 1.5; padding: 7px 10px; max-height: 220px; }
  .send { display: grid; place-items: center; width: 36px; height: 36px; flex: none; padding: 0; border: 0; border-radius: var(--radius-sm); background: var(--accent); color: var(--on-accent); }
  .send:disabled { opacity: 0.45; }
  .send.stop { background: var(--surface-3); color: var(--text); }
  .edit { color: var(--text-muted); }
  .where { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; font-size: 0.8rem; line-height: 1.45; color: var(--text-faint); }
  .where span { flex: 1 1 260px; min-width: 0; }
  .drawer { height: min(70dvh, 560px); }
</style>
