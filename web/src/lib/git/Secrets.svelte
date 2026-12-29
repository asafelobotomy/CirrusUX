<script lang="ts">
  // A repository's build secrets: names and dates only. A value is typed
  // here once, goes straight to the gateway and is never shown again.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import IconTile from '../components/IconTile.svelte';
  import { fmtDay } from '../time.svelte';
  import { KeyRound, Pencil, Plus, Trash2 } from '../icons';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { deleteSecret, listSecrets, putSecret, type Repo } from './api';
  import type { SecretInfo } from './builds';

  let { repo }: { repo: Repo } = $props();
  let list = $state<SecretInfo[]>([]);
  let key = $state('');
  let value = $state('');
  let adding = $state(false);
  let box = $state<HTMLInputElement>();
  function open(name = '') {
    key = name;
    value = '';
    adding = true;
    setTimeout(() => box?.focus());
  }
  // Why a name can't be used, or '' (build.SecretNameRe, build.ReservedName).
  const nameWhy = $derived(!key ? '' : /^(HOME|CI|PATH|CIRRUS_.*)$/.test(key) ? `${key} is a name CirrusUX sets itself. Pick another.`
    : /^[A-Z_][A-Z0-9_]{0,63}$/.test(key) ? '' : 'Only capital letters, digits and underscores, not starting with a digit, up to 64.');
  const valid = $derived(!!key && !nameWhy && value.length >= 8);

  $effect(() => {
    listSecrets(repo.name).then((l) => (list = l), () => {});
  });

  function save() {
    const [k, v] = [key, value];
    const replacing = list.some((s) => s.name === k);
    ask({
      title: `${replacing ? 'Replace' : 'Set'} secret ${k}?`,
      body: `Only builds you start by hand get it, in steps that ask for ${k}. Never shown again.`,
      command: `set_build_secret repo=${repo.name} name=${k} value=(hidden)`,
      confirmLabel: replacing ? 'Replace' : 'Save',
      changelog: `${replacing ? 'Replaced' : 'Set'} secret ${k} for builds of ${repo.name}`,
      undo: 'Delete it, or set the old value again',
      run: () => {
        if (!mode.live) return toast(`Secret ${k} saved (demo: nothing changed)`, 'info');
        putSecret(repo.name, k, v).then((l) => { list = l; key = value = ''; adding = false; toast(`Secret ${k} saved`, 'ok'); }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }

  function remove(k: string) {
    ask({
      title: `Delete secret ${k}?`,
      body: `Builds that use it will fail until it's set again.`,
      command: `delete_build_secret repo=${repo.name} name=${k}`,
      confirmLabel: 'Delete',
      danger: true,
      changelog: `Deleted secret ${k} for builds of ${repo.name}`,
      run: () => {
        if (!mode.live) return toast(`Secret ${k} deleted (demo: nothing changed)`, 'info');
        deleteSecret(repo.name, k).then((l) => { list = l; }, (e) => toast(String(e?.message ?? e), 'warn'));
      },
    });
  }
</script>

<Card title="Build secrets" subtitle="For deploy tokens and the like. Push builds never get them." info="A step asks for a secret by name. You can replace a value, but never read it back.">
  {#snippet actions()}{#if !adding}<Button size="sm" onclick={() => open()}>{#snippet icon()}<Plus />{/snippet}Add secret</Button>{/if}{/snippet}
  {#if list.length}
    <ul class="c-list">
      {#each list as s (s.name)}
        <li><IconTile tone="neutral"><KeyRound /></IconTile><div class="c-item"><code>{s.name}</code><span>Set {fmtDay(new Date(s.updated))}</span></div>
          <div class="c-end"><Button size="sm" variant="ghost" label="Replace…" aria-label="Replace {s.name}" onclick={() => open(s.name)}>{#snippet icon()}<Pencil />{/snippet}</Button><Button size="sm" variant="danger" label="Delete…" aria-label="Delete {s.name}" onclick={() => remove(s.name)}>{#snippet icon()}<Trash2 />{/snippet}</Button></div></li>
      {/each}
    </ul>
  {:else if !adding}<p class="muted">No secrets yet.</p>{/if}
  {#if adding}
    <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (valid) save(); }}>
      <div class="c-grid" style="--min: 220px">
        <label class="c-field">Name<input class="c-input mono" bind:value={key} placeholder="DEPLOY_TOKEN" spellcheck="false" autocomplete="off" />{#if nameWhy}<span class="c-warn" role="alert">{nameWhy}</span>{:else}<small>Capital letters, digits and underscores.</small>{/if}</label>
        <label class="c-field">Value<input class="c-input mono" type="password" bind:this={box} bind:value autocomplete="off" />{#if value && value.length < 8}<span class="c-warn" role="alert">Too short: 8 characters or more.</span>{:else}<small>8 characters or more.</small>{/if}</label>
      </div>
      <div class="c-row"><Button type="submit" variant="primary" disabled={!valid}>Save…</Button><Button type="button" variant="ghost" onclick={() => { adding = false; key = value = ''; }}>Cancel</Button></div>
    </form>
  {/if}
</Card>
