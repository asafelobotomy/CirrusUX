<script lang="ts">
  // Your own page on Cirrus Git: when you commit, where, and the names and
  // addresses it knows you by.
  import { onMount } from 'svelte';
  import Badge from '../lib/components/Badge.svelte';
  import Button from '../lib/components/Button.svelte';
  import Card from '../lib/components/Card.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import Dialog from '../lib/components/Dialog.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import Meter from '../lib/components/Meter.svelte';
  import PageHead from '../lib/components/PageHead.svelte';
  import Segmented from '../lib/components/Segmented.svelte';
  import Heatmap from '../lib/git/Heatmap.svelte';
  import { mode } from '../lib/api.svelte';
  import { activity, loadActivity, myName, saveMe, today } from '../lib/git/activity.svelte';
  import { getBuildKey, listTokens, type BuildKey, type GitToken } from '../lib/git/api';
  import { gitHref } from '../lib/git/diff';
  import { calendar, countWords, figures, plural, span, years } from '../lib/git/people';
  import { ask, toast } from '../lib/state/ui.svelte';
  import { fmtAgo } from '../lib/time.svelte';
  import { GitCommit, Info, KeyRound, Pencil, Plus, ShieldCheck } from '../lib/icons';

  let tokens = $state<GitToken[]>([]);
  let key = $state<BuildKey | null>(null);
  let showKey = $state(false);
  onMount(() => {
    void loadActivity();
    listTokens().then((l) => (tokens = l), () => {});
    getBuildKey().then((k) => (key = k), () => {});
  });

  let period = $state(0);
  const data = $derived(activity.data);
  const all = $derived(data ? figures(data.days, span(today()).from, today(), today(), true) : null);
  const s = $derived(span(today(), period || undefined));
  const shown = $derived(data ? figures(data.days, s.from, s.to, today(), true) : null);
  const since = $derived(data?.first ? new Date(data.first).toLocaleDateString('en-GB', { month: 'long', year: 'numeric', timeZone: mode.tz }) : '');
  const work = $derived([...(data?.repos ?? [])].sort((a, b) => b.mine - a.mine).slice(0, 8));
  const top = $derived(Math.max(1, ...work.map((r) => r.mine)));
  const emails = $derived((data?.me.emails ?? []).map((e) => ({ email: e, n: data?.emails.find((x) => x.email === e)?.commits ?? 0 })));
  const others = $derived((data?.emails ?? []).filter((e) => !e.mine));

  let editing = $state(false);
  let adding = $state(false);
  let name = $state('');
  let email = $state('');
  const validEmail = $derived(/^[^\s@<>]+@[^\s@<>]+$/.test(email.trim()));

  function save(n: string, list: string[], done: string): void {
    saveMe(n, list).then(() => toast(done, 'ok'), (e: Error) => toast(e.message, 'warn'));
  }
  function rename(e: SubmitEvent): void {
    e.preventDefault();
    editing = false;
    save(name.trim(), data?.me.emails ?? [], 'Profile saved');
  }
  function add(which: string): void {
    adding = false;
    save(data?.me.name ?? '', [...(data?.me.emails ?? []), which.trim().toLowerCase()], `Commits by ${which.trim()} now count as yours`);
    email = '';
  }
  function forget(e: string): void {
    ask({
      title: `Forget ${e}?`, body: 'Its commits stay where they are. They stop counting as yours.', command: `git profile: remove ${e}`,
      undoNote: 'Add the address again.', confirmLabel: 'Forget it', changelog: `Removed ${e} from a Git profile`,
      run: () => save(data?.me.name ?? '', (data?.me.emails ?? []).filter((x) => x !== e), `${e} no longer counts as yours`),
    });
  }
</script>

<div class="c-page">
  <PageHead title="Your Cirrus Git profile" lede="Only people who can sign in to this panel can see it." />
  {#if activity.error}
    <p class="c-warn">{activity.error}</p>
  {:else if !data || !all || !shown}
    <p class="muted">Counting commits…</p>
  {:else}
    <Card>
      <div class="c-row who">
        <span class="av" aria-hidden="true">{myName().trim()[0]?.toUpperCase() ?? '?'}</span>
        <div class="c-grow">
          <p class="c-state">{myName()}</p>
          <p class="muted c-wrap">{#if mode.user}<code>{mode.user}</code>{/if}{mode.user && since ? ' · ' : ''}{since ? `commits here since ${since}` : ''}</p>
        </div>
        <Button size="sm" onclick={() => ((name = data?.me.name ?? ''), (editing = true))}>{#snippet icon()}<Pencil />{/snippet}Edit profile</Button>
      </div>
      <div class="stats">
        <div class="c-stat"><strong>{all.year.toLocaleString('en-GB')}</strong><span>commits this year</span></div>
        <div class="c-stat"><strong>{plural(all.run, 'day')}</strong><span>current run</span></div>
        <div class="c-stat"><strong>{plural(all.longest, 'day')}</strong><span>longest run in a year</span></div>
        <div class="c-stat"><strong>{all.weekday || 'None yet'}</strong><span>busiest day</span></div>
        <div class="c-stat"><strong>{data.repos.filter((r) => r.mine).length}</strong><span>repositories with your work</span></div>
      </div>
    </Card>

    <Card title="Your commits" subtitle="Each square is a day. Counted from the email on each commit.">
      {#snippet actions()}<Segmented bind:value={period} options={[{ value: 0, label: 'Last year' }, ...years(data!.days, true).slice(0, 4).map((y) => ({ value: y, label: String(y) }))]} label="Which year" />{/snippet}
      <Heatmap weeks={calendar(data.days, s.from, s.to, true)} label="{plural(shown.total, 'commit')} by you{period ? ` in ${period}` : ' in the last year'}" />
      <p class="c-note"><Info />{#if !shown.total}Nothing counts as yours here. Add the address you commit with below.{:else}{plural(shown.total, 'commit')}{period ? ` in ${period}` : ' in the last year'}{shown.month ? `, most of them in ${shown.month.name}` : ''}.{shown.quiet ? ` ${countWords(shown.quiet.weeks, 'quiet week')} around ${shown.quiet.month}.` : ''}{/if}</p>
    </Card>

    <div class="c-side">
      <Card title="Latest commits" subtitle="Yours, in every repository.">
        <ul class="c-list">
          {#each data.recentMine as c (c.repo + c.sha)}
            <li>
              <span class="faint"><GitCommit size={16} /></span>
              <div class="c-item"><a class="plain" href={gitHref({ repo: c.repo, tab: 'commit', sha: c.sha })}>{c.subject}</a><span><code>{c.repo}</code> · <code>{c.ref}</code> · {fmtAgo(new Date(c.time))}</span></div>
              <code class="faint c-small">{c.sha.slice(0, 8)}</code>
            </li>
          {:else}<li class="muted">None yet.</li>{/each}
        </ul>
      </Card>
      <Card title="Where the work went">
        <div class="work">
          {#each work as r (r.name)}
            <a class="c-trim" href={gitHref({ repo: r.name, tab: 'commits' })}>{r.name}</a><Meter value={r.mine / top} label="{r.name}: {plural(r.mine, 'commit')}" /><span class="num muted">{r.mine.toLocaleString('en-GB')}</span>
          {:else}<p class="muted">No repositories yet.</p>{/each}
        </div>
      </Card>
    </div>

    <div class="c-grid" style="--min: 420px">
      <Card title="How Git knows it's you" subtitle="Commits with any of these addresses are counted as yours. It only counts: it gives nobody access.">
        {#snippet actions()}<Button size="sm" onclick={() => (adding = true)}>{#snippet icon()}<Plus />{/snippet}Add an email</Button>{/snippet}
        <ul class="c-list">
          <li><div class="c-item"><span>Name shown here</span><span>{data.me.name || 'Not set'}</span></div><Button size="sm" variant="ghost" onclick={() => ((name = data?.me.name ?? ''), (editing = true))}>Change…</Button></li>
          {#each emails as e (e.email)}
            <li><div class="c-item"><code>{e.email}</code><span>{plural(e.n, 'commit')}</span></div><Button size="sm" variant="ghost" onclick={() => forget(e.email)}>Forget…</Button></li>
          {/each}
        </ul>
      </Card>
      <Card title="Your ways in" subtitle="Tokens and keys that stand for you.">
        <ul class="c-list">
          <li><IconTile tone="neutral"><KeyRound size={16} /></IconTile><div class="c-item"><span>{plural(tokens.length, 'access token')}</span><span>{tokens.map((t) => t.name).join(', ') || 'Git signs in through the panel instead'}</span></div><Button size="sm" onclick={() => (location.hash = '#/git')}>Manage</Button></li>
          {#if key}
            <li><IconTile tone="ok"><ShieldCheck size={16} /></IconTile><div class="c-item"><span>Signing key for build records</span><span>This server's, not yours alone: it signs what every build made.</span></div><Button size="sm" onclick={() => (showKey = true)}>Show the key</Button></li>
          {/if}
        </ul>
      </Card>
    </div>
  {/if}
</div>

<Dialog bind:open={editing} label="Edit profile">
  <form class="c-stack" onsubmit={rename}>
    <h2>Edit profile</h2>
    <label class="c-field">Name<input class="c-input" bind:value={name} maxlength="80" /><small>Shown in this panel. The name on your commits is set on your own computer, with git config user.name.</small></label>
    <div class="end"><Button type="button" onclick={() => (editing = false)}>Cancel</Button><Button variant="primary" type="submit">Save</Button></div>
  </form>
</Dialog>

<Dialog bind:open={adding} label="Add an email">
  <form class="c-stack" onsubmit={(e) => { e.preventDefault(); if (validEmail) add(email); }}>
    <h2>Add an email</h2>
    <label class="c-field">Address on your commits<input class="c-input mono" type="email" bind:value={email} maxlength="200" autocomplete="off" /></label>
    {#if others.length}
      <div class="c-tight"><span class="c-eyebrow">Seen on commits here</span>
        <ul class="c-list">{#each others.slice(0, 6) as o (o.email)}<li><div class="c-item"><code>{o.email}</code><span>{o.name}, {plural(o.commits, 'commit')}</span></div><Button size="sm" type="button" onclick={() => add(o.email)}>That's me</Button></li>{/each}</ul>
      </div>
    {/if}
    <div class="end"><Button type="button" onclick={() => (adding = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!validEmail}>Add</Button></div>
  </form>
</Dialog>

<Dialog bind:open={showKey} label="Signing key for build records">
  {#if key}
    <div class="c-stack">
      <h2>Signing key for build records</h2>
      <p class="muted">The public half. Save it as <code>allowed_signers</code> to check a record a build made (docs/BUILDS.md).</p>
      <CodeLine text={key.allowedSigners} label="Copy the key" wrap />
      <div class="c-row"><Badge>{key.signer}</Badge></div>
      <div class="end"><Button variant="primary" onclick={() => (showKey = false)}>Done</Button></div>
    </div>
  {/if}
</Dialog>

<style>
  .av { flex: none; display: grid; place-items: center; width: 72px; height: 72px; border-radius: 50%; background: var(--accent-soft); color: var(--accent); font-size: 2rem; font-weight: 700; }
  .who { gap: 18px; }
  .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 16px; }
  .plain { color: inherit; text-decoration: none; } .plain:hover { text-decoration: underline; }
  .work { display: grid; grid-template-columns: minmax(0, 1fr) minmax(60px, 1fr) auto; gap: 14px; align-items: center; font-size: 0.867rem; }
  .work a { font-family: var(--font-mono); color: inherit; text-decoration: none; }
  h2 { font-size: 1.334rem; font-weight: 700; }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
</style>
