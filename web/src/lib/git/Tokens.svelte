<script lang="ts">
  // Personal access tokens: git's password where the panel's sign-in
  // can't reach it (a reverse proxy's login page, scripts).
  import CodeText from './CodeText.svelte';
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import Dialog from '../components/Dialog.svelte';
  import { createToken, listRepos, listTokens, revokeToken, type GitToken } from './api';
  import { gitData } from './state.svelte';
  import { mode } from '../api.svelte';
  import { ask, toast } from '../state/ui.svelte';
  import { fmtAgo, fmtDay } from '../time.svelte';
  import { Plus } from '../icons';
  import CodeLine from '../components/CodeLine.svelte';

  let v = $state(0);
  const tokens = $derived.by(() => {
    void v;
    return listTokens();
  });
  let name = $state('');
  let scope = $state<GitToken['scope']>('read-write');
  // One repository or all of them, and how long the token lasts.
  let repo = $state('');
  let days = $state(0);
  const repos = $derived.by(() => {
    void gitData.v;
    return listRepos().then((l) => l.map((r) => r.name), () => [] as string[]);
  });
  const ended = (t: GitToken) => !!t.expires && new Date(t.expires).getTime() <= Date.now();
  let secret = $state('');
  let shown = $state(false);
  let making = $state(false);
  let mine = $state.raw<GitToken[]>([]);
  $effect(() => { tokens.then((l) => (mine = l), () => {}); });
  // Two tokens with one name can't be told apart later, so the gateway refuses the second.
  const twin = $derived(mine.some((t) => t.name === name.trim() && (!mode.live || t.owner === mode.user)));
  // Each new token starts from the same choices, not the last one's.
  function open() {
    name = '';
    scope = 'read-write';
    repo = '';
    days = 0;
    making = true;
  }

  async function make(e: SubmitEvent) {
    e.preventDefault();
    if (!name.trim() || twin) return;
    try {
      const made = await createToken(name.trim(), scope, repo, days);
      secret = made.secret;
      making = false;
      shown = true;
      name = '';
      v++;
    } catch (err) {
      toast((err as Error).message, 'warn');
    }
  }

  function revoke(t: GitToken) {
    ask({
      title: `Revoke the token "${t.name}"?`,
      body: `Made ${fmtDay(new Date(t.created))}, ${t.lastUsed ? `last used ${fmtAgo(new Date(t.lastUsed))}` : 'never used'}. Anything using it stops working. This can't be undone.`,
      command: `revoke token ${t.name}`,
      confirmLabel: 'Revoke',
      danger: true,
      changelog: `Revoked Git access token "${t.name}"`,
      run: () => void revokeToken(t.id).then(() => v++, (err: Error) => toast(err.message, 'warn')),
    });
  }
</script>

<Card title="Access tokens" subtitle="Passwords for git on your other machines.">
  {#snippet actions()}<Button size="sm" onclick={open}>{#snippet icon()}<Plus />{/snippet}New token</Button>{/snippet}
  {#await tokens then list}
    {#if list.length}
      <div class="c-scroll">
        <table class="c-table">
          <thead><tr><th>Token</th><th>Can</th><th>Reaches</th><th>Last used</th><th><span class="sr-only">Revoke</span></th></tr></thead>
          <tbody>
            {#each list as t (t.id)}
              <tr>
                <th scope="row">{t.name}{#if mode.live && t.owner !== mode.user}<small>Made as {t.owner}</small>{/if}<small>Made {fmtDay(new Date(t.created))}</small>{#if t.expires}<small class:c-warn={ended(t)}>{ended(t) ? 'Ended' : 'Works until'} {fmtDay(new Date(t.expires))}</small>{/if}</th>
                <td><Badge tone={t.scope === 'read' ? 'neutral' : 'accent'}>{t.scope === 'read' ? 'Read only' : 'Read and write'}</Badge></td>
                <td>{#if t.repo}<code>{t.repo}</code>{:else}All repositories{/if}</td>
                <td>{t.lastUsed ? fmtAgo(new Date(t.lastUsed)) : 'Never'}</td>
                <td class="r"><Button size="sm" variant="danger" aria-label="Revoke {t.name}" onclick={() => revoke(t)}>Revoke…</Button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="muted">{#if mode.gitToken}No tokens. git needs one as its password to clone and push.{:else}No tokens. Over <code>tailscale serve</code>, git signs in without one.{/if}</p>
    {/if}
  {:catch e}
    <p class="c-warn"><CodeText text={e.message} /></p>
  {/await}
</Card>

<Dialog bind:open={making} label="New token">
  <form class="c-stack" onsubmit={make}>
    <h2>New token</h2>
    <label class="c-field">Name<input class="c-input" bind:value={name} placeholder="Laptop" maxlength="60" />{#if twin}<span class="c-warn">You have a token called {name.trim()}. Pick another name.</span>{/if}</label>
    <div class="c-grid" style="--min: 150px">
      <label class="c-field">Access<select class="c-input" bind:value={scope}><option value="read">Read only</option><option value="read-write">Read and write</option></select></label>
      <label class="c-field">Repositories<select class="c-input" bind:value={repo}>
        <option value="">Every repository</option>
        {#await repos then names}{#each names as n (n)}<option value={n}>Only {n}</option>{/each}{/await}
      </select></label>
      <label class="c-field">Expires after<select class="c-input" bind:value={days}>
        <option value={0}>Never</option><option value={30}>30 days</option><option value={90}>90 days</option><option value={365}>A year</option>
      </select></label>
    </div>
    <div class="end"><Button type="button" onclick={() => (making = false)}>Cancel</Button><Button variant="primary" type="submit" disabled={!name.trim() || twin}>Create token</Button></div>
  </form>
</Dialog>

<Dialog bind:open={shown} label="New token">
  <div class="c-stack">
    <h2>New token</h2>
    <p class="muted">Copy it now: it won't be shown again. Use it as the password when git asks.</p>
    <CodeLine text={secret} label="Copy token" wrap />
    <div class="end"><Button variant="primary" onclick={() => ((shown = false), (secret = ''))}>Done</Button></div>
  </div>
</Dialog>

<style>
  h2 { font-size: 1.334rem; font-weight: 700; }
  small { display: block; font-weight: 400; font-size: 0.834rem; color: var(--text-muted); }
  .end { display: flex; justify-content: flex-end; gap: 10px; }
  .c-field select { width: 100%; }
</style>
