<script lang="ts">
  // One model connection: its models, a check that one answers, and for
  // Ollama a download.
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import Menu from '../components/Menu.svelte';
  import Meter from '../components/Meter.svelte';
  import { fmtBytes } from '../chat/stream';
  import { sameModel } from '../chat/types';
  import { kindLabel, models, pull, setDefault, testConn, type Conn, type Progress, type TestResult } from '../state/models.svelte';
  import { mode } from '../api.svelte';
  import { CircleAlert, CircleCheck, Cloud, Cpu, Download, FileText, Loader, Pencil, Trash2 } from '../icons';

  let { conn, onedit, onremove }: { conn: Conn; onedit: () => void; onremove: () => void } = $props();

  let trying = $state('');
  let tried = $state<Record<string, TestResult>>({});
  let want = $state('');
  let progress = $state<Progress | null>(null);
  let pullError = $state('');
  let stopper: AbortController | null = null;

  const draft = $derived({ name: conn.name, kind: conn.kind, base: conn.base, key: '', models: conn.models, ownNetwork: conn.ownNetwork });

  async function tryModel(m: string) {
    trying = m;
    tried[m] = await testConn(draft, conn.id, m);
    trying = '';
  }
  async function download(e: SubmitEvent) {
    e.preventDefault();
    const m = want.trim();
    if (!m) return;
    stopper = new AbortController();
    progress = { status: 'starting' };
    pullError = '';
    const why = await pull(conn.id, m, (p) => (progress = p), stopper.signal);
    progress = null;
    if (!why) want = '';
    else if (why !== 'stopped') pullError = why;
  }
  const said = (r: TestResult): string =>
    r.error ? `No answer: ${r.error}.` : r.tools ? 'Works, and can look things up on the server.' : 'Works for general questions. It can’t use tools, so it can’t look things up on the server.';
</script>

<Card>
  <div class="c-stack">
    <div class="c-between">
      <div class="c-item">
        <strong>{conn.name}</strong>
        <span>{kindLabel(conn.kind)} at <code>{conn.base}</code>{conn.hasKey ? ` · key${conn.keyHint ? ` ending in ${conn.keyHint}` : ' set'}` : ''}</span>
      </div>
      <div class="c-end">
        {#if conn.local}<Badge tone="ok">{#snippet icon()}<Cpu />{/snippet}On your network</Badge>
        {:else}<Badge tone="info">{#snippet icon()}<Cloud />{/snippet}Hosted</Badge>{/if}
        {#if conn.fromFile}<Badge>{#snippet icon()}<FileText />{/snippet}Set in gateway.env</Badge>
        {:else}<Menu label="More for {conn.name}" items={[{ label: 'Change…', icon: Pencil, run: onedit }, { label: 'Remove…', icon: Trash2, danger: true, run: onremove }]} />{/if}
      </div>
    </div>

    {#if conn.models.length}
      <ul class="c-list">
        {#each conn.models as m (m)}
          {@const first = sameModel(models.fallback, { conn: conn.id, model: m })}
          <li>
            <div class="c-item">
              <span class="name">{m}{#if first}<Badge tone="accent">Default</Badge>{/if}</span>
              {#if tried[m]}<span class:c-bad={!!tried[m].error} class:c-ok={!tried[m].error && tried[m].tools}>{said(tried[m])}</span>{/if}
            </div>
            <div class="c-end">
              <Button size="sm" variant="ghost" disabled={!!trying} onclick={() => tryModel(m)}>{#snippet icon()}{#if trying === m}<Loader />{:else}<CircleCheck />{/if}{/snippet}{trying === m ? 'Asking it…' : 'Try it'}</Button>
              {#if !first}<Button size="sm" variant="ghost" onclick={() => setDefault({ conn: conn.id, model: m })}>Make default</Button>{/if}
            </div>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="c-note"><CircleAlert /><span>No models yet.{conn.fromFile ? '' : conn.kind === 'ollama' ? ' Download one below, or pick some under Change.' : ' Pick some under Change.'}</span></p>
    {/if}

    {#if conn.kind === 'ollama' && !conn.fromFile}
      <form class="pull" onsubmit={download}>
        <label class="c-field c-grow">Download a model
          <input class="c-input mono" bind:value={want} placeholder="qwen3:8b" autocomplete="off" spellcheck="false" disabled={!!progress} />
          <small>A name from ollama.com/library. Often several gigabytes.</small>
        </label>
        {#if progress}<Button type="button" onclick={() => stopper?.abort()}>Stop</Button>
        {:else}<Button type="submit" disabled={!want.trim()}>{#snippet icon()}<Download />{/snippet}Download</Button>{/if}
      </form>
      {#if progress}
        <div class="c-tight">
          <Meter value={progress.completed ?? 0} max={progress.total || 1} label="Download progress" />
          <span class="c-small muted">{progress.total ? `${fmtBytes(progress.completed ?? 0)} of ${fmtBytes(progress.total)}` : progress.status}. Leaving this page pauses it.</span>
        </div>
      {/if}
      {#if pullError}<p class="c-note c-bad"><CircleAlert /><span>Download failed: {pullError}.</span></p>{/if}
    {/if}
    {#if conn.fromFile}<p class="c-small muted">Set in <code>gateway.env</code> on {mode.gateway} (ASSISTANT_PROVIDER). Change it there, then restart the gateway.</p>{/if}
  </div>
</Card>

<style>
  .name { display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap; font-family: var(--font-mono); font-size: 0.9rem; }
  .pull { display: flex; align-items: flex-end; gap: 10px; flex-wrap: wrap; }
  .pull :global(button) { margin-bottom: 1.6em; }
  code { font-size: 0.867em; overflow-wrap: anywhere; }
</style>
