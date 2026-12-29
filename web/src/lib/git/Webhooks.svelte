<script lang="ts">
  // Webhooks: addresses this repository tells when it is pushed to and
  // when a build of it ends (docs/GIT.md "Webhooks").
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { Trash2 } from '../icons';
  import { addWebhook, deleteWebhook, listWebhooks, testWebhook, type Webhook } from './api';
  import { hookTitle } from './diff';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo } from '../time.svelte';

  let { repo }: { repo: string } = $props();
  let list = $state<Webhook[]>([]);
  let url = $state('');
  let secret = $state('');
  let label = $state('');
  let busy = $state('');
  $effect(() => { listWebhooks(repo).then((l) => (list = l), () => {}); });

  const urlOK = $derived(/^https?:\/\/[^\s/@]+(\/[!-~]*)?$/.test(url.trim()) && !url.includes('#'));
  const fail = (e: unknown) => toast(String((e as Error)?.message ?? e), 'warn');
  const hostOf = (to: string) => { try { return new URL(to).host; } catch { return to; } };

  function add() {
    const [to, key, called] = [url.trim(), secret, label.trim()];
    const host = hostOf(to);
    ask({
      title: `Send webhooks to ${host}?`,
      body: `Each push to ${repo} and each build that ends is told to ${host}: branch and tag names, commit ids, who pushed, and how the build went. No code, no token and no secret is sent.`,
      command: `add_webhook repo=${repo} host=${host}${key ? ' secret=(hidden)' : ''}`,
      confirmLabel: 'Add',
      changelog: `Added a webhook to ${repo}, to ${host}`,
      undo: 'Remove the webhook',
      run: () => {
        if (!mode.live) return toast('Added (demo: nothing changed)', 'info');
        addWebhook(repo, to, key, called).then((l) => { list = l; url = ''; secret = ''; label = ''; toast('Webhook added', 'ok'); }, fail);
      },
    });
  }
  function remove(h: Webhook) {
    ask({
      title: `Remove the webhook ${hookTitle(h, list)}?`,
      body: `Nothing more about ${repo} is sent to ${h.host}. Its address and secret are forgotten.`,
      command: `delete_webhook repo=${repo} host=${h.host}`,
      confirmLabel: 'Remove',
      changelog: `Removed a webhook from ${repo}`,
      run: () => deleteWebhook(repo, h.id).then((l) => (list = l), fail),
    });
  }
  function test(h: Webhook) {
    busy = h.id;
    testWebhook(repo, h.id).then((l) => { list = l; toast(`Test sent to ${hookTitle(h, list)}`, 'ok'); }, (e) => { fail(e); listWebhooks(repo).then((l) => (list = l), () => {}); }).finally(() => (busy = ''));
  }
</script>

<Card title="Webhooks" subtitle="Tell another program about pushes and builds." info="Each message is JSON, posted from the gateway's machine and named in the X-Cirrus-Event header: push, build or ping. With a secret, X-Cirrus-Signature holds sha256= and the HMAC-SHA256 of the body, so the receiver can check who sent it. Up to five for a repository.">
  {#if list.length}
    <ul>
      {#each list as h (h.id)}
        <li>
          <div class="what">
            <strong class:mono={!h.name}>{hookTitle(h, list)}</strong>
            <span class="c-small" class:muted={!h.lastError} class:c-warn={!!h.lastError}>
              {h.name ? `${h.host} · ` : ''}{#if h.lastError}{h.lastError}{:else if h.lastAt}Last sent {fmtAgo(new Date(h.lastAt))} ({h.lastEvent}){:else}Nothing sent yet{/if}{h.signed ? ' · signed' : ''}
            </span>
          </div>
          <Button size="sm" disabled={busy === h.id} aria-label="Send a test to {hookTitle(h, list)}" onclick={() => test(h)}>Send a test</Button>
          <Button size="sm" variant="danger" label="Remove…" aria-label="Remove {hookTitle(h, list)}" onclick={() => remove(h)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if list.length < 5}
    <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (urlOK) add(); }}>
      <div class="c-grid" style="--min: 240px">
        <label class="c-field">Address<input class="c-input mono" bind:value={url} placeholder="https://example.com/hook" spellcheck="false" autocomplete="off" /><span class="muted c-small">Only its host is shown again.</span></label>
        <label class="c-field">Secret, if the receiver checks one<input class="c-input mono" type="password" bind:value={secret} maxlength="200" autocomplete="off" /><span class="muted c-small">Signs each message. Never sent itself.</span></label>
        <label class="c-field">Name (optional)<input class="c-input" bind:value={label} maxlength="40" placeholder="Chat room" autocomplete="off" /><span class="muted c-small">Tells apart two on the same host.</span></label>
      </div>
      <div><Button type="submit" disabled={!urlOK}>Add…</Button></div>
    </form>
  {/if}
</Card>

<style>
  ul { list-style: none; margin: 0 0 16px; padding: 0; }
  li { display: flex; align-items: center; gap: 10px; padding: 8px 0; border-top: 1px solid var(--line); }
  li:first-child { border-top: 0; }
  .what { flex: 1; min-width: 0; display: grid; gap: 2px; }
</style>
