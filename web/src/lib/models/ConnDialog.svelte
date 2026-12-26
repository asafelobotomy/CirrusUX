<script lang="ts">
  import { untrack } from 'svelte';
  // Adding a model connection, or changing one: where it is, a check that
  // it answers, and which of its models the chat offers.
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Toggle from '../components/Toggle.svelte';
  import { fmtBytes } from '../chat/stream';
  import { models, probe, saveConn, testConn, type Conn, type ConnDraft, type Found, type TestResult } from '../state/models.svelte';
  import { mode } from '../api.svelte';
  import { CircleAlert, CircleCheck, Cloud, Cpu, Loader, Lock } from '../icons';

  let { open = $bindable(false), conn = null, where = 'local' }: {
    open?: boolean;
    /** The connection to change; null adds one. */
    conn?: Conn | null;
    /** For a new one: on the owner's hardware, or a hosted service. */
    where?: 'local' | 'hosted';
  } = $props();

  const blank = (): ConnDraft => ({ name: '', kind: '', base: '', key: '', models: [], ownNetwork: false });
  let d = $state<ConnDraft>(blank());
  let found = $state<Found[] | null>(null);
  let result = $state<TestResult | null>(null);
  let checking = $state(false);
  let saving = $state(false);
  let error = $state('');
  let extra = $state('');

  const kinds = $derived(models.kinds.filter((k) => (conn ? true : where === 'local' ? k.local || k.id === 'compatible' : !k.local)));
  const kind = $derived(models.kinds.find((k) => k.id === d.kind));
  const listed = $derived([...new Set([...(result?.models ?? []), ...d.models])].sort());

  // Fresh each time it opens, and only then: what it sets up isn't watched.
  $effect(() => {
    if (open) untrack(reset);
  });
  function reset() {
    result = null; error = ''; extra = ''; found = null;
    if (conn) {
      d = { name: conn.name, kind: conn.kind, base: conn.base, key: '', models: [...conn.models], ownNetwork: conn.ownNetwork };
      return;
    }
    const first = where === 'local' ? 'ollama' : 'anthropic';
    d = { ...blank(), kind: first, base: models.kinds.find((k) => k.id === first)?.base ?? '', ownNetwork: where === 'local' };
    if (where === 'local') void probe().then((f) => { found = f; if (f[0] && open) use(f[0]); });
  }

  function use(f: Found) {
    d.kind = f.kind; d.base = f.base; d.ownNetwork = true;
    result = null;
    void check();
  }
  function pickKind() {
    d.base = kind?.base ?? '';
    d.ownNetwork = !!kind?.local || (d.kind === 'compatible' && where === 'local');
    result = null;
  }
  async function check() {
    checking = true; error = '';
    result = await testConn(d, conn?.id);
    checking = false;
    // The first check of a new connection offers what it found, up to a few.
    if (!conn && result.listed && !d.models.length && result.models.length <= 3) d.models = [...result.models];
  }
  function toggle(m: string) {
    d.models = d.models.includes(m) ? d.models.filter((x) => x !== m) : [...d.models, m];
  }
  function addTyped() {
    const m = extra.trim();
    if (m && !d.models.includes(m)) d.models = [...d.models, m];
    extra = '';
  }
  async function save(e: SubmitEvent) {
    e.preventDefault();
    addTyped();
    saving = true;
    error = await saveConn(conn?.id ?? null, d);
    saving = false;
    if (!error) open = false;
  }
</script>

<Dialog bind:open label={conn ? `Change ${conn.name}` : 'Add a model'} wide>
  <form class="c-stack" onsubmit={save}>
    <h2>{conn ? `Change ${conn.name}` : where === 'local' ? 'A model on your own hardware' : 'A model from a hosted service'}</h2>

    {#if !conn && where === 'local'}
      <div class="found">
        {#if found === null}
          <p class="c-note"><Loader /><span>Looking on {mode.server}{mode.setup === 'split' ? ` and ${mode.gateway}` : ''} for Ollama, LM Studio and llama.cpp…</span></p>
        {:else if found.length}
          {#each found as f (f.base)}
            <button type="button" class="hit" class:on={d.base === f.base} onclick={() => use(f)}>
              <Cpu size={16} /><span><strong>{models.kinds.find((k) => k.id === f.kind)?.label} on {f.where}</strong><small>{f.models} model{f.models === 1 ? '' : 's'} there already</small></span>
            </button>
          {/each}
        {:else}
          <p class="c-note"><CircleAlert /><span>Nothing answered on {mode.server}{mode.setup === 'split' ? ` or ${mode.gateway}` : ''}. If the model runs on another computer, such as a desktop with a graphics card, type its address below. To start from nothing, install Ollama (ollama.com) on the machine that will run it.</span></p>
        {/if}
      </div>
    {/if}

    <div class="c-grid" style="--min: 220px">
      <label class="c-field">{where === 'local' && !conn ? 'What runs it' : 'Service'}
        <select class="c-input" bind:value={d.kind} onchange={pickKind} disabled={!!conn} style="width: 100%">
          {#each kinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
        </select>
      </label>
      <label class="c-field">Name in the panel
        <input class="c-input" bind:value={d.name} maxlength="60" placeholder={kind?.label ?? ''} />
      </label>
    </div>
    <label class="c-field">Address
      <input class="c-input mono" bind:value={d.base} oninput={() => (result = null)} placeholder="http://192.0.2.10:11434/v1" autocomplete="off" spellcheck="false" />
      <small>{kind?.local ? `As ${mode.gateway} reaches it. 127.0.0.1 is ${mode.gateway} itself; for another computer use its name or address on your network or tailnet.` : 'Most end in /v1.'}</small>
    </label>
    {#if !kind?.local}
      <label class="c-field">Key
        <input class="c-input mono" type="password" bind:value={d.key} oninput={() => (result = null)} autocomplete="off" placeholder={conn?.hasKey ? `Kept as it is${conn.keyHint ? ` (ends in ${conn.keyHint})` : ''}` : kind?.key ? 'From the service’s console' : 'Only if it asks for one'} />
        <small><Lock size={12} /> Kept on {mode.gateway} in a file only the gateway can read. It is never shown again, here or anywhere.</small>
      </label>
    {/if}
    {#if d.kind === 'compatible'}
      <Toggle bind:checked={d.ownNetwork} label="This server is on my own network" hint="Then what the chat reads from the server is sent to it unmasked, but for passwords and keys. It only counts when the address is a private one." />
    {/if}

    <div class="c-row">
      <Button type="button" onclick={check} disabled={checking || !d.base.trim()}>{#snippet icon()}{#if checking}<Loader />{:else}<CircleCheck />{/if}{/snippet}{checking ? 'Checking…' : 'Check that it answers'}</Button>
      {#if result?.listed}<span class="c-small c-ok">It answered, with {result.models.length} model{result.models.length === 1 ? '' : 's'}.</span>
      {:else if result?.error}<span class="c-small c-bad">It didn't work: {result.error}.</span>{/if}
    </div>

    <fieldset>
      <legend>Models to offer in the chat</legend>
      {#if listed.length}
        <ul class="picks">
          {#each listed as m (m)}
            <li><label><input type="checkbox" checked={d.models.includes(m)} onchange={() => toggle(m)} /><span class="c-wrap">{m}</span>{#if result?.sizes?.[m]}<small>{fmtBytes(result.sizes[m])}</small>{/if}</label></li>
          {/each}
        </ul>
      {:else}
        <p class="c-small muted">{result?.listed ? 'It has no models yet.' : 'Check the connection to list its models, or type a name.'}{d.kind === 'ollama' ? ' You can download one after saving.' : ''}</p>
      {/if}
      <div class="c-row typed">
        <input class="c-input mono" bind:value={extra} placeholder="Or type a model's name" aria-label="A model's name" autocomplete="off" spellcheck="false" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addTyped(); } }} />
        <Button type="button" variant="ghost" onclick={addTyped} disabled={!extra.trim()}>Add</Button>
      </div>
    </fieldset>

    {#if !kind?.local && d.kind !== 'compatible'}
      <p class="c-note"><Cloud /><span>Conversations with these models are sent to {kind?.label}. What the chat reads from {mode.server} is masked first; what you type is sent as written, but for passwords and keys.</span></p>
    {/if}
    {#if error}<p class="c-note c-bad"><CircleAlert /><span>{error}</span></p>{/if}
    <div class="c-row end">
      <Button variant="ghost" type="button" onclick={() => (open = false)}>Cancel</Button>
      <Button variant="primary" type="submit" disabled={saving || !d.kind || (!!kind?.key && !d.key && !conn?.hasKey)}>{saving ? 'Saving…' : conn ? 'Save' : 'Add it'}</Button>
    </div>
  </form>
</Dialog>

<style>
  h2 { font-size: 1.134rem; font-weight: 600; }
  .found { display: flex; flex-direction: column; gap: 8px; }
  .hit { display: flex; align-items: center; gap: 12px; text-align: left; padding: 10px 14px; border-radius: var(--radius-sm); border: 1px solid var(--border-strong); background: var(--surface-2); color: var(--text); }
  .hit.on { border-color: var(--accent); background: var(--accent-soft); }
  .hit span { display: flex; flex-direction: column; }
  .hit small { color: var(--text-muted); font-size: 0.834rem; }
  fieldset { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 12px 14px; margin: 0; display: flex; flex-direction: column; gap: 10px; min-width: 0; }
  legend { padding: 0 6px; font-size: 0.867rem; font-weight: 500; color: var(--text-muted); }
  .picks { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; max-height: 190px; overflow-y: auto; }
  .picks label { display: flex; align-items: center; gap: 10px; padding: 5px 2px; font-size: 0.9rem; }
  .picks small { margin-left: auto; color: var(--text-faint); white-space: nowrap; }
  .typed .c-input { flex: 1; min-width: 160px; width: auto; }
  .end { justify-content: flex-end; }
  .c-field small { display: inline-flex; gap: 6px; align-items: baseline; }
</style>
