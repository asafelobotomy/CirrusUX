<script lang="ts">
  // What went wrong while nobody was looking: the list, where else it is
  // posted, and which kinds to be told of.
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import Toggle from '../lib/components/Toggle.svelte';
  import CodeText from '../lib/git/CodeText.svelte';
  import { deleteNoticeAddress, getNotices, KINDS, putNoticeAddress, putNoticeKinds, readNotices, testNotices, type Kind, type NoticesView } from '../lib/notices/api';
  import { live } from '../lib/state/live.svelte';
  import { ask, toast } from '../lib/state/ui.svelte';
  import { mode } from '../lib/api.svelte';
  import { fmtAgo } from '../lib/time.svelte';
  import { Check } from '../lib/icons';

  let v = $state<NoticesView | null>(null);
  let url = $state('');
  let format = $state<'ntfy' | 'json'>('ntfy');
  let all = $state(false);
  let busy = $state(false);
  let shown = $state(false);
  const show = (n: NoticesView) => { v = n; format = n.format ?? 'ntfy'; live.unread = n.unread; };
  const fail = (e: unknown) => toast(String((e as Error)?.message ?? e), 'warn');
  // Again whenever the panel hears of a new one.
  $effect(() => { void live.unread; getNotices().then((n) => { if (n.unread !== v?.unread || !v) show(n); }, fail); });

  const urlOK = $derived(/^https?:\/\/[^\s/@]+(\/[!-~]*)?$/.test(url.trim()) && !url.includes('#'));
  const list = $derived(all ? (v?.list ?? []) : (v?.list ?? []).slice(0, 10));
  const kinds = $derived((v?.kinds ?? []).filter((k) => KINDS[k] && (mode.git || !KINDS[k].git)));

  function read() {
    if (mode.live) return void readNotices().then(show, fail);
    if (v) show({ ...v, unread: 0, list: v.list.map((n) => ({ ...n, read: true })) });
  }
  function save() {
    const to = url.trim();
    let host = to;
    try { host = new URL(to).host; } catch { /* the gateway says why */ }
    ask({
      title: `Post notices to ${host}?`,
      body: `${host} gets each notice as it happens: its title, one line of what went wrong, and the names of the server, app, repository or infected file. Never code or passwords.`,
      command: `set_notice_address host=${host} format=${format}`,
      confirmLabel: 'Save',
      changelog: `Set notices to be posted to ${host}`,
      undoNote: 'Stop posting at any time.',
      run: () => {
        if (!mode.live) { if (v) v.host = host; return; }
        putNoticeAddress(to, format).then((n) => { show(n); url = ''; shown = false; toast('Address saved', 'ok'); }, fail);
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
      undoNote: 'Type the address again to go on.',
      run: () => {
        if (!mode.live) { if (v) v.host = undefined; return; }
        deleteNoticeAddress().then(show, fail);
      },
    });
  }
  function test() {
    if (!mode.live) return toast('Demo: nothing was sent', 'info');
    busy = true;
    testNotices().then((n) => { show(n); toast(`Test sent to ${n.host}`, 'ok'); }, fail).finally(() => (busy = false));
  }
  function turn(k: Kind, on: boolean) {
    if (!v) return;
    const off = on ? v.off.filter((x) => x !== k) : [...v.off, k];
    v.off = off;
    if (mode.live) putNoticeKinds(off).then(show, (e) => { fail(e); void getNotices().then(show); });
  }
</script>

<div class="c-page">
  <PageHead title="Notices" lede="What went wrong while you were away.">
    {#snippet actions()}{#if v?.unread}<Button onclick={read}>{#snippet icon()}<Check />{/snippet}Mark all read</Button>{/if}{/snippet}
  </PageHead>

  {#if v}
    <Card>
      {#if v.list.length === 0}
        <p class="muted">Nothing has gone wrong.</p>
      {:else}
        <ul class="c-list">
          {#each list as n (n.id)}
            <li>
              <span class="dot" class:new={!n.read}>{#if !n.read}<span class="sr-only">New</span>{/if}</span>
              <a class="c-item" href={n.link ?? '#/home'}><span>{n.title}</span>{#if n.text}<span class="c-wrap"><CodeText text={n.text} /></span>{/if}</a>
              <time class="muted c-small" datetime={n.time}>{fmtAgo(new Date(n.time))}</time>
            </li>
          {/each}
        </ul>
        {#if v.list.length > 10}<div><Button size="sm" variant="ghost" onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show all ${v.list.length}`}</Button></div>{/if}
      {/if}
    </Card>

    <Card title="Send to your phone" subtitle={v.host ? `Each notice is also posted to ${v.host}.` : 'Nothing leaves the server until you set an address.'}
      info="ntfy is a free app that shows what is posted to an address you make up. Anyone who knows an address on ntfy.sh can read it, so make it long. JSON is for a webhook of your own.">
      <form class="c-row send" onsubmit={(e) => { e.preventDefault(); if (urlOK) save(); }}>
        <label class="c-field grow">{v.host ? 'New address' : 'Address'}<input class="c-input mono" type={shown ? 'text' : 'password'} bind:value={url} placeholder="https://ntfy.sh/a-long-name" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
        <Button variant="ghost" aria-pressed={shown} onclick={() => (shown = !shown)}>{shown ? 'Hide' : 'Show'}</Button>
        <label class="c-field">Sent as<select class="c-input" bind:value={format}><option value="ntfy">ntfy</option><option value="json">JSON</option></select></label>
        <Button type="submit" disabled={!urlOK}>Save…</Button>
        {#if v.host}<Button onclick={test} disabled={busy}>Send a test</Button><Button variant="ghost" onclick={stop}>Stop posting…</Button>{/if}
      </form>
      {#if url.trim() && !urlOK}<p class="c-warn c-small" role="alert">That isn't a web address this can post to. Use one like https://ntfy.sh/a-long-name, without spaces or #.</p>{/if}
      {#if v.sendError}<p class="c-warn c-small">The last notice wasn't posted: <CodeText text={v.sendError} /></p>{/if}
    </Card>

    <Card title="Tell me about">
      <div class="c-grid kinds" style="--min: 260px">
        {#each kinds as k (k)}
          <Toggle bind:checked={() => !v!.off.includes(k), (on) => turn(k, on)} label={KINDS[k].label} hint={KINDS[k].hint} />
        {/each}
      </div>
    </Card>
  {/if}
</div>

<style>
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; }
  .dot.new { background: var(--warn); }
  li a { flex: 1; color: inherit; text-decoration: none; }
  li a:hover span:first-child { text-decoration: underline; }
  time { flex: none; }
  .send { align-items: flex-end; }
  .grow { flex: 1; min-width: 220px; }
  .kinds { gap: 16px 32px; }
</style>
