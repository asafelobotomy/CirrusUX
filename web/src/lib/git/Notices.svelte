<script lang="ts">
  // Notices: builds that failed, copies and bring-ins that stopped, damage
  // a health check found. Listed here, and posted to one address if set.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import CodeText from './CodeText.svelte';
  import { deleteNoticeAddress, getNotices, putNoticeAddress, readNotices, testNotices, type Notices } from './api';
  import { gitData } from './state.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { mode } from '../api.svelte';
  import { fmtAgo } from '../time.svelte';

  let v = $state<Notices | null>(null);
  let url = $state('');
  let format = $state<'ntfy' | 'json'>('ntfy');
  let all = $state(false);
  let busy = $state(false);
  const show = (n: Notices) => { v = n; format = n.format ?? 'ntfy'; };
  $effect(() => { void gitData.v; getNotices().then(show, () => {}); });

  const urlOK = $derived(/^https?:\/\/[^\s/@]+(\/[!-~]*)?$/.test(url.trim()) && !url.includes('#'));
  const list = $derived(all ? (v?.list ?? []) : (v?.list ?? []).slice(0, 5));
  const fail = (e: unknown) => toast(String((e as Error)?.message ?? e), 'warn');

  function save() {
    const to = url.trim();
    let host = to;
    try { host = new URL(to).host; } catch { /* the gateway says why */ }
    ask({
      title: `Post notices to ${host}?`,
      body: `Each notice is sent to ${host} as it happens: its title, a line of what went wrong, and the repository's name. No code and no token is sent. The address is kept on the gateway and only its host is shown again.`,
      command: `set_notice_address host=${host} format=${format}`,
      confirmLabel: 'Save',
      changelog: `Set notices to be posted to ${host}`,
      undo: 'Stop posting, or set the old address again',
      run: () => {
        if (!mode.live) return toast('Saved (demo: nothing changed)', 'info');
        putNoticeAddress(to, format).then((n) => { show(n); url = ''; toast('Address saved', 'ok'); }, fail);
      },
    });
  }
  function stop() {
    ask({
      title: 'Stop posting notices?',
      body: `Nothing more is sent to ${v?.host}. Notices still show here.`,
      command: 'delete_notice_address',
      confirmLabel: 'Stop posting',
      changelog: 'Stopped posting notices off the server',
      run: () => {
        if (!mode.live) return toast('Stopped (demo: nothing changed)', 'info');
        deleteNoticeAddress().then(show, fail);
      },
    });
  }
  function test() {
    busy = true;
    testNotices().then((n) => { show(n); toast(`Test sent to ${n.host}`, 'ok'); }, fail).finally(() => (busy = false));
  }
</script>

{#if v}
  <Card title={v.unread ? `Notices, ${v.unread} new` : 'Notices'} subtitle="Failed builds, stopped copies and damage found by a health check.">
    {#if v.list.length === 0}
      <p class="muted">Nothing has gone wrong.</p>
    {:else}
      <ul>
        {#each list as n (n.id)}
          <li class:new={!n.read}>
            <a href={n.link ?? '#/git'}><strong>{n.title}</strong>{#if n.text}<span class="muted c-wrap"><CodeText text={n.text} /></span>{/if}</a>
            <time class="muted c-small" datetime={n.time}>{fmtAgo(new Date(n.time))}</time>
          </li>
        {/each}
      </ul>
      <div class="c-row">
        {#if v.unread}<Button size="sm" onclick={() => readNotices().then(show, fail)}>Mark all read</Button>{/if}
        {#if v.list.length > 5}<Button size="sm" variant="ghost" onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show all ${v.list.length}`}</Button>{/if}
      </div>
    {/if}
    <form class="c-row send" onsubmit={(e) => { e.preventDefault(); if (urlOK) save(); }}>
      <label class="c-field grow">{v.host ? `Also posted to ${v.host}` : 'Also post them to an address'}<input class="c-input mono" type="password" bind:value={url} placeholder={v.host ? 'A new address, to replace it' : 'https://ntfy.sh/your-topic'} autocomplete="off" /></label>
      <label class="c-field">Sent as<select class="c-input" bind:value={format}><option value="ntfy">ntfy</option><option value="json">JSON</option></select></label>
      <Button type="submit" disabled={!urlOK}>Save…</Button>
      {#if v.host}<Button onclick={test} disabled={busy}>Send a test</Button><Button variant="ghost" onclick={stop}>Stop posting…</Button>{/if}
    </form>
    {#if v.sendError}<p class="c-warn c-small">The last notice wasn't posted: <CodeText text={v.sendError} /></p>{/if}
  </Card>
{/if}

<style>
  ul { list-style: none; margin: 0 0 12px; padding: 0; border: 1px solid var(--border); border-radius: var(--radius-sm); overflow: hidden; }
  li { display: flex; gap: 14px; align-items: baseline; padding: 9px 12px; }
  li + li { border-top: 1px solid var(--border); }
  li.new { box-shadow: inset 3px 0 0 var(--warn, #e0a030); }
  li a { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; color: inherit; text-decoration: none; }
  li a:hover strong { text-decoration: underline; }
  li span { font-size: 0.834rem; }
  time { flex: none; }
  .send { align-items: flex-end; margin-top: 6px; }
  .grow { flex: 1; min-width: 220px; }
</style>
