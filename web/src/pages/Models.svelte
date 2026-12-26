<script lang="ts">
  // Where the chat's models run: on the owner's own hardware, or a hosted
  // service they have a key for (docs/CHAT.md). Owners only.
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Dialog from '../lib/components/Dialog.svelte';
  import Meter from '../lib/components/Meter.svelte';
  import ConnCard from '../lib/models/ConnCard.svelte';
  import ConnDialog from '../lib/models/ConnDialog.svelte';
  import { loadModels, models, removeConn, type Conn } from '../lib/state/models.svelte';
  import { go } from '../lib/state/ui.svelte';
  import { isOwner, mode } from '../lib/api.svelte';
  import { Cloud, Cpu, Lock, MessageCircle } from '../lib/icons';

  let adding = $state(false);
  let where = $state<'local' | 'hosted'>('local');
  let editing = $state<Conn | null>(null);
  let removing = $state<Conn | null>(null);

  $effect(() => void loadModels());

  const count = $derived(models.connections.reduce((n, c) => n + c.models.length, 0));
  const hosted = $derived(models.connections.some((c) => !c.local));
  const heading = $derived(
    !models.loaded ? 'Models' : !models.connections.length ? 'No model is set up yet' : count === 1 ? 'The chat has one model' : `The chat has ${count} models`,
  );
  function add(w: 'local' | 'hosted') {
    where = w;
    editing = null;
    adding = true;
  }
</script>

<div class="c-page">
  <PageHead title={heading} lede="The chat and the assistant talk to a model you choose: one that runs on your own hardware, or a hosted service you have a key for. You can have several and pick between them in a conversation.">
    {#snippet actions()}{#if count}<Button onclick={() => go('chat')}>{#snippet icon()}<MessageCircle />{/snippet}Open the chat</Button>{/if}{/snippet}
  </PageHead>

  {#if !isOwner()}
    <Card><p class="c-note"><Lock /><span>Only the owner of this panel sets up models.</span></p></Card>
  {:else}
    <div class="c-grid" style="--min: 300px">
      <Card title="On your own hardware" subtitle="Ollama, LM Studio or llama.cpp, on {mode.server} or another computer of yours. Nothing you ask leaves your network, and there is no bill.">
        <div><Button variant={models.connections.length ? 'secondary' : 'primary'} onclick={() => add('local')}>{#snippet icon()}<Cpu />{/snippet}Find or add one</Button></div>
      </Card>
      <Card title="A hosted service" subtitle="Anthropic, OpenAI, xAI, Google, OpenRouter or any service with an OpenAI-style address. Faster and more capable, paid for by use, and your conversations go to that company.">
        <div><Button onclick={() => add('hosted')}>{#snippet icon()}<Cloud />{/snippet}Add one with a key</Button></div>
      </Card>
    </div>

    {#if models.connections.length}
      <section class="c-stack">
        <h2 class="c-eyebrow">Set up</h2>
        {#each models.connections as c (c.id)}
          <ConnCard conn={c} onedit={() => { editing = c; adding = true; }} onremove={() => (removing = c)} />
        {/each}
      </section>
    {/if}

    {#if hosted && models.budget.limit}
      <Card title="Today's budget for hosted models" subtitle="A hosted service charges by the token, so the gateway stops at a daily limit (CIRRUS_ASSISTANT_DAILY_TOKENS). Models on your own hardware don't count.">
        <div class="c-tight">
          <Meter value={models.budget.used} max={models.budget.limit} tone={models.budget.used / models.budget.limit > 0.8 ? 'warn' : 'accent'} label="Tokens used today" />
          <span class="c-small muted">{models.budget.used.toLocaleString('en-GB')} of {models.budget.limit.toLocaleString('en-GB')} tokens used today.</span>
        </div>
      </Card>
    {/if}
  {/if}
</div>

<ConnDialog bind:open={adding} conn={editing} {where} />

<Dialog bind:open={() => !!removing, (v) => { if (!v) removing = null; }} label="Remove a model connection" danger>
  {#if removing}
    <div class="c-stack">
      <h2>Remove {removing.name}?</h2>
      <p class="muted">The chat stops offering its models{removing.hasKey ? ', and its key is deleted from the gateway' : ''}. Conversations that used it are kept, and carry on with another model.{removing.kind === 'ollama' ? ' The models themselves stay on the machine Ollama runs on.' : ''}</p>
      <div class="c-row end"><Button variant="ghost" onclick={() => (removing = null)}>Keep it</Button><Button variant="danger" onclick={() => { const c = removing!; removing = null; void removeConn(c); }}>Remove</Button></div>
    </div>
  {/if}
</Dialog>

<style>
  h2:not(.c-eyebrow) { font-size: 1.134rem; font-weight: 600; }
  .end { justify-content: flex-end; }
</style>
