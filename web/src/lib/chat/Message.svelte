<script lang="ts">
  // One message of a conversation: what the person wrote, or an answer
  // with what it looked at, what it proposes and what it cost.
  import Markdown from '../git/Markdown.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import { lookedAt, REPORT_TOOL, toolName } from '../state/assistant.svelte';
  import { confirmAction } from '../state/actions';
  import { fmtCost } from './stream';
  import type { ChatMsg } from './types';
  import { Check, CircleAlert, Copy, Database, Pencil, RotateCcw } from '../icons';

  let { msg, writing = false, thinking = '', last = false, onedit, onretry }: {
    msg: ChatMsg;
    /** Still being written: no actions yet. */
    writing?: boolean;
    thinking?: string;
    /** The latest answer, which can be asked for again. */
    last?: boolean;
    onedit?: () => void;
    onretry?: () => void;
  } = $props();

  let copied = $state(false);
  let dismissed = $state(false);
  function copy() {
    void navigator.clipboard?.writeText(msg.text).then(() => {
      copied = true;
      setTimeout(() => (copied = false), 1600);
    });
  }
  const looks = $derived(lookedAt(msg.tools));
  const cost = $derived(fmtCost(msg.ms, msg.tokens));
</script>

{#if msg.role === 'user'}
  <div class="msg user">
    <p>{msg.text}</p>
    {#if onedit}<button class="act" onclick={onedit} aria-label="Edit this message and ask again" title="Edit and ask again"><Pencil size={14} /></button>{/if}
  </div>
{:else}
  <div class="msg bot" class:error={msg.error}>
    {#if thinking && !msg.text}<details class="think" open><summary>Thinking</summary><p>{thinking}</p></details>{/if}
    {#if msg.tools?.length}
      <div class="meta">{#if looks.length}<span class="c-eyebrow">Looked at</span>{#each looks as t (t)}<Badge>{toolName(t)}</Badge>{/each}{/if}
        {#if msg.tools.includes(REPORT_TOOL)}<a class="c-small" href="#/logs/reports">Bug report in Logs</a>{/if}
        {#if msg.cached}<Badge tone="sleep">{#snippet icon()}<Database />{/snippet}From the last report</Badge>{/if}
      </div>
    {/if}
    {#if msg.error}
      <p class="c-note c-bad"><CircleAlert /><span>{msg.text}</span></p>
    {:else if msg.text}
      <Markdown text={msg.text} copy />
    {:else if writing}
      <div class="typing" aria-label="Writing an answer"><span></span><span></span><span></span></div>
    {/if}
    {#if msg.stopped}<p class="c-small note">Stopped here.</p>{/if}
    {#if msg.noTools && !writing}<p class="c-small note">This model can't look things up on the server. For that, pick one that can use tools.</p>{/if}
    {#if msg.proposal && !dismissed}
      <div class="prop">
        <strong>{msg.proposal.label || msg.proposal.action}</strong>
        <div class="c-row">
          <Button size="sm" variant="primary" onclick={() => void confirmAction({ action: msg.proposal!.action, args: msg.proposal!.args }, { source: 'assistant' })}>Review…</Button>
          <Button size="sm" variant="ghost" onclick={() => (dismissed = true)}>Not now</Button>
        </div>
      </div>
    {/if}
    {#if !writing}
      <div class="foot">
        {#if !msg.error && msg.text}<button class="act" onclick={copy} aria-label={copied ? 'Copied' : 'Copy answer'} title={copied ? 'Copied' : 'Copy'}>{#if copied}<Check size={14} />{:else}<Copy size={14} />{/if}</button>{/if}
        {#if last && onretry}<button class="act" onclick={onretry} aria-label="Ask again" title="Ask again"><RotateCcw size={14} /></button>{/if}
        {#if msg.model}<span class="c-small cost">{msg.model}{cost ? ` · ${cost}` : ''}</span>{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .msg { display: flex; flex-direction: column; gap: 10px; min-width: 0; font-size: 0.967rem; line-height: 1.55; }
  .user { align-self: flex-end; flex-direction: row; align-items: flex-end; gap: 6px; max-width: min(88%, 640px); }
  .user p { white-space: pre-wrap; overflow-wrap: anywhere; background: var(--accent-soft); padding: 10px 14px; border-radius: 14px 14px 4px 14px; min-width: 0; }
  .user .act { order: -1; opacity: 0; }
  .user:hover .act, .user .act:focus-visible { opacity: 1; }
  @media (hover: none) { .user .act { opacity: 1; } }
  .bot :global(.md) { max-width: none; }
  .meta { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
  .note { color: var(--text-faint); }
  .prop { display: flex; flex-direction: column; gap: 12px; padding: 14px; border-radius: var(--radius); border: 1px solid var(--border-strong); background: var(--surface-2); max-width: 460px; }
  .foot { display: flex; align-items: center; gap: 4px; min-height: 28px; }
  .cost { color: var(--text-faint); margin-left: 6px; }
  .act { display: grid; place-items: center; width: 28px; height: 28px; flex: none; padding: 0; border: 0; border-radius: var(--radius-sm); background: none; color: var(--text-faint); }
  .act:hover, .act:focus-visible { background: var(--hover); color: var(--text); }
  .think { color: var(--text-muted); font-size: 0.867rem; border-left: 2px solid var(--border-strong); padding-left: 12px; }
  .think summary { cursor: pointer; font-weight: 600; }
  .think p { white-space: pre-wrap; margin-top: 6px; max-height: 180px; overflow: auto; }
  .typing { display: flex; gap: 4px; padding: 8px 2px; }
  .typing span { width: 6px; height: 6px; border-radius: 50%; background: var(--text-faint); animation: b 1s infinite ease-in-out; }
  .typing span:nth-child(2) { animation-delay: 0.15s; } .typing span:nth-child(3) { animation-delay: 0.3s; }
  @keyframes b { 0%, 80%, 100% { opacity: 0.3; transform: translateY(0); } 40% { opacity: 1; transform: translateY(-3px); } }
</style>
