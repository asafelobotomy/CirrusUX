<script lang="ts">
  // Who to log in as, and for a shell or for files.
  import Button from '../components/Button.svelte';
  import Segmented from '../components/Segmented.svelte';
  import { people } from '../access';
  import { live } from '../state/live.svelte';
  import { mode } from '../api.svelte';
  import { Clock, FolderOpen, KeyRound, Play, ShieldCheck, TriangleAlert } from '../icons';
  import { hasPanelKey, hostKeyLines } from './hints';
  import { openTab, terms, type Kind } from './sessions.svelte';
  let { kind = $bindable('ssh'), user = $bindable(''), asleep }: { kind?: Kind; user?: string; asleep: boolean } = $props();

  const accounts = $derived(people(live.access).filter((u) => !u.locked));
  $effect(() => {
    if (!user && accounts.length) user = accounts[0].name;
  });
  const running = $derived(terms.tabs.filter((t) => t.state !== 'ended').length);
  const sftpOff = $derived(kind === 'sftp' ? terms.sftpOff : '');
  const why = $derived(asleep ? 'The server is asleep.' : running >= terms.max ? `${terms.max} are open. End one first.` : sftpOff ? 'Files (sftp) is off on this gateway.' : undefined);
  // The account that was picked, if it hasn't allowed the panel's key yet.
  const noKey = $derived(!!terms.panelKey && !!user && accounts.some((a) => a.name === user) && !hasPanelKey(accounts.find((a) => a.name === user), terms.panelKey));
  const ssh = $derived(live.access?.ssh);
  const passwords = $derived(!ssh || ssh.passwordAuth || ssh.kbdInteractive);
  const hostKeys = $derived(terms.sameHost ? hostKeyLines(ssh?.hostKeys) : []);
  let busy = $state(false);
  let error = $state('');

  async function connect(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!user || why || busy) return;
    busy = true;
    error = '';
    try {
      await openTab(user, kind);
    } catch {
      error = "The terminal didn't load. Refresh the page and try again.";
    } finally {
      busy = false;
    }
  }
</script>

<form onsubmit={connect}>
  <div class="c-row">
    <Segmented label="Session" bind:value={kind} options={[{ value: 'ssh', label: 'Shell' }, { value: 'sftp', label: 'Files (sftp)' }]} />
    <label class="who"><span>as</span>
      {#if accounts.length}
        <select class="c-input" bind:value={user}>{#each accounts as a (a.name)}<option value={a.name}>{a.name}</option>{/each}</select>
      {:else}
        <input class="c-input mono" bind:value={user} placeholder="login name" autocomplete="username" autocapitalize="none" spellcheck="false" />
      {/if}
    </label>
    <Button variant="primary" type="submit" disabled={!user || busy || !!why} title={why}>{#snippet icon()}<Play />{/snippet}{busy ? 'Connecting…' : 'Connect'}</Button>
  </div>
  {#if error}<p class="c-bad c-small" role="alert">{error}</p>{/if}
  {#if sftpOff}<p class="c-note" role="alert"><span class="c-warn"><TriangleAlert size={15} /></span>{sftpOff}</p>
  {:else if kind === 'sftp'}
    <p class="c-note"><FolderOpen /><span>Files (sftp) lists, renames and removes files on {mode.server} by typed commands. It has no folder on your computer, so <code>get</code> and <code>put</code> don't work here. To move files to or from your computer, use the <a href="#/file-manager">File manager</a>.</span></p>
  {/if}
  {#if noKey}
    <p class="c-note"><span class="c-warn"><TriangleAlert size={15} /></span><span>{user} hasn't allowed the panel's key. {passwords ? `This will ask for ${user}'s password.` : `${mode.server} takes no passwords over SSH, so this will be refused.`} To use the key, go to <a href="#/accounts">Accounts</a> and choose <strong>Allow Terminal</strong> for {user}.</span></p>
  {:else}
    <p class="c-note"><span class="c-ok"><ShieldCheck size={15} /></span>Log in with the panel's key if the account allows it, or else its password and code.</p>
  {/if}
  <p class="c-note"><span class="c-warn"><TriangleAlert size={15} /></span>Commands run at once: nothing here is confirmed or can be undone.</p>
  <p class="c-note"><KeyRound /><span>The first connection shows the server's host key and asks if you trust it.
    {#if hostKeys.length}Type <code>yes</code> only if it shows {hostKeys.length > 1 ? 'one of these' : 'this'}:{#each hostKeys as k (k)}<br /><code class="fp">{k}</code>{/each}
    {:else}Compare it with what <code>ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</code> prints on the server before you type <code>yes</code>.{/if}</span></p>
  <p class="c-note"><Clock />A session goes on when you leave the page. It closes after 30 idle minutes, or 12 hours at most.</p>
</form>

<style>
  form { display: flex; flex-direction: column; gap: 14px; padding: 22px; }
  .who { display: flex; gap: 8px; align-items: center; color: var(--text-muted); }
  .who input { max-width: 180px; }
  .fp { overflow-wrap: anywhere; }
</style>
