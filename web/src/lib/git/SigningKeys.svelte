<script lang="ts">
  // Signing keys: the owner's public keys. A commit signed with one of
  // them shows as verified (docs/GIT.md "Signed commits").
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { Trash2 } from '../icons';
  import { getSigningKeys, putSigningKeys, type SigningKey } from './api';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';

  let list = $state<SigningKey[]>([]);
  let line = $state('');
  $effect(() => { getSigningKeys().then((l) => (list = l), () => {}); });

  const ok = $derived(/^ssh-ed25519 [A-Za-z0-9+/=]{60,80}( .*)?$/.test(line.trim()));
  // The server checks only Ed25519 signatures (docs/GIT.md), so another kind of key is refused, with why.
  const problem = $derived(
    !line.trim() || ok ? ''
      : /^(ssh-(rsa|dss)|ecdsa-sha2-|sk-(ssh|ecdsa)-)/.test(line.trim()) ? 'Only Ed25519 keys can be checked. This is another kind of key.'
      : /PRIVATE KEY/.test(line) ? "That is a private key. Paste the line of the .pub file instead, and keep this one to yourself."
      : 'Paste one line that starts with ssh-ed25519.');
  const fail = (e: unknown) => toast(String((e as Error)?.message ?? e), 'warn');
  const send = (keys: string[], done: string) => {
    if (!mode.live) return toast('Demo: nothing changed', 'info');
    putSigningKeys(keys).then((l) => { list = l; line = ''; toast(done, 'ok'); }, fail);
  };
  const add = () => send([...list.map((k) => k.line), line.trim()], 'Key added');
  function remove(k: SigningKey) {
    ask({
      title: 'Remove this signing key?',
      body: `Commits signed with ${k.fingerprint} will show as signed by a key that isn't listed. Nothing in any repository changes.`,
      command: `remove_signing_key ${k.fingerprint}`,
      confirmLabel: 'Remove',
      changelog: 'Changed the keys that signed commits are checked against',
      undo: 'Add the key again',
      run: () => send(list.filter((x) => x.fingerprint !== k.fingerprint).map((x) => x.line), 'Key removed'),
    });
  }
  const comment = (k: SigningKey) => k.line.split(' ').slice(2).join(' ');
</script>

<Card title="Signing keys" subtitle="Commits signed with these show as verified." info="Public keys only, so nothing here is secret. The server checks SSH signatures made with Ed25519 keys. To sign: git config gpg.format ssh, git config user.signingkey ~/.ssh/id_ed25519.pub, git config commit.gpgsign true. A commit signed with GPG or another kind of key shows as signed but not checked.">
  {#if list.length}
    <ul>
      {#each list as k (k.fingerprint)}
        <li><span class="what"><code class="c-wrap">{k.fingerprint}</code>{#if comment(k)}<span class="muted c-small">{comment(k)}</span>{/if}</span><Button size="sm" variant="danger" label="Remove…" aria-label="Remove {comment(k) || k.fingerprint}" onclick={() => remove(k)}>{#snippet icon()}<Trash2 />{/snippet}</Button></li>
      {/each}
    </ul>
  {/if}
  {#if list.length < 10}
    <form class="c-row" onsubmit={(e) => { e.preventDefault(); if (ok) add(); }}>
      <input class="c-input mono" bind:value={line} placeholder="ssh-ed25519 AAAA… you@laptop" aria-label="A public key" aria-invalid={problem ? 'true' : undefined} spellcheck="false" autocomplete="off" />
      <Button type="submit" disabled={!ok}>Add</Button>
    </form>
    {#if problem}<p class="c-warn c-small" role="alert">{problem}</p>
    {:else}<p class="muted c-small">Paste the one line of a file such as <code>~/.ssh/id_ed25519.pub</code>.</p>{/if}
  {/if}
</Card>

<style>
  ul { list-style: none; margin: 0 0 14px; padding: 0; }
  li { display: flex; align-items: center; gap: 10px; padding: 8px 0; border-top: 1px solid var(--line); }
  li:first-child { border-top: 0; }
  .what { flex: 1; min-width: 0; display: grid; gap: 2px; }
  form input { flex: 1; min-width: 0; }
  p { margin: 8px 0 0; }
</style>
