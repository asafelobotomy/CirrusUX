<script lang="ts">
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import IconTile from '../lib/components/IconTile.svelte';
  import AccountCard from '../lib/access/AccountCard.svelte';
  import { agentCan, live, needsAgent } from '../lib/state/live.svelte';
  import { api, isOwner, mode, signOut } from '../lib/api.svelte';
  import { loginMethods, people, sshAllowed } from '../lib/access';
  import { confirmCreateAccount } from '../lib/state/actions';
  import { power } from '../lib/state/power.svelte';
  import { go } from '../lib/state/ui.svelte';
  import { countWords } from '../lib/git/people';
  import { Info, KeyRound } from '../lib/icons';

  const acc = $derived(live.access);
  const ssh = $derived(acc?.ssh);
  const shown = $derived(acc ? [...people(acc), ...acc.users.filter((u) => u.uid === 0)] : []);
  const others = $derived(acc ? acc.users.filter((u) => u.uid >= 1000 && !u.canLogin) : []);
  const canIn = $derived(ssh?.installed ? shown.filter((u) => sshAllowed(ssh, u) && loginMethods(ssh, u).length).length : 0);

  let newName = $state('');
  let newRole = $state<'user' | 'admin'>('user');
  const nameOk = $derived(/^[a-z_][a-z0-9_-]{0,31}$/.test(newName) && !acc?.users.some((u) => u.name === newName));
  const asleep = $derived(mode.live && power.state !== 'awake');
  function create() {
    if (!nameOk) return;
    confirmCreateAccount(newName, newRole);
    newName = '';
  }

  // The gateway's own key, which an account can accept for the Terminal.
  let panelKey = $state('');
  $effect(() => {
    if (!mode.terminal) return;
    if (!mode.live) {
      panelKey = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIdemoPanelKey cirrusux-terminal@gateway';
      return;
    }
    api<{ publicKey?: string }>('/api/terminal', { headers: { 'X-Cirrus-Request': '1' } })
      .then((r) => (panelKey = r.publicKey ?? ''))
      .catch(() => (panelKey = ''));
  });
</script>

<div class="c-page">
  <PageHead title={!acc ? 'No accounts reported' : canIn ? countWords(canIn, 'account can log in', 'accounts can log in') : 'Nobody can log in over SSH'}
    lede="Who can log in to {mode.server} over SSH, and with what. Locking an account takes effect straight away." />

  <Card>
    <div class="c-row">
      <IconTile><KeyRound /></IconTile>
      <div class="c-item"><span>Signing in to this panel is separate</span><span>{mode.user ? `You're signed in to CirrusUX as ${mode.user}. ` : ''}The accounts below belong to {mode.server} itself. {mode.onePerson ? 'How you sign in to the panel' : 'Who may open this panel, and what they may do in it,'} is on {isOwner() ? 'the People page' : 'your sign-in page, or ask an owner'}.</span></div>
      <div class="c-end">
        {#if isOwner()}<Button size="sm" onclick={() => go('people')}>People</Button>{/if}
        <Button size="sm" variant={isOwner() ? 'ghost' : 'secondary'} onclick={() => go('my-sign-in')}>Your sign-in</Button>
        {#if mode.local}<Button size="sm" variant="ghost" onclick={signOut}>Sign out</Button>{/if}
      </div>
    </div>
  </Card>

  {#if !acc || !ssh}
    <Card><p class="muted">{mode.server} hasn't reported its accounts. Set <code>ACCESS=yes</code> in <code>/etc/cirrusux/helper.env</code> on it.</p></Card>
  {:else}
    <Card title="How SSH lets people in" subtitle="Read from sshd's own settings.">
      {#if !ssh.installed}
        <p class="muted">OpenSSH's server isn't installed.</p>
      {:else}
        <dl class="ways">
          <div><dt>SSH server</dt><dd class:c-bad={!ssh.running}>{ssh.running ? 'Running' : 'Stopped'}{ssh.ports.length ? `, port ${ssh.ports.join(', ')}` : ''}</dd></div>
          <div><dt>Keys</dt><dd>{ssh.pubkeyAuth ? 'On' : 'Off'}</dd></div>
          <div><dt>Passwords</dt><dd class:c-warn={ssh.passwordAuth}>{ssh.passwordAuth ? 'On' : 'Off'}</dd></div>
          <div><dt>One-time codes</dt><dd>{ssh.totp ? 'Asked for' : 'Not set up'}</dd></div>
          <div><dt>Root</dt><dd class:c-warn={ssh.rootLogin === 'yes'}>{ssh.rootLogin === 'yes' ? 'Can log in' : ssh.rootLogin === 'no' ? 'No logins' : 'Keys only'}</dd></div>
          {#if ssh.authMethods}<div><dt>Every login needs</dt><dd><code>{ssh.authMethods}</code></dd></div>{/if}
          {#if ssh.allowUsers?.length}<div><dt>Allowed</dt><dd><code class="c-wrap">{ssh.allowUsers.join(' ')}</code></dd></div>{/if}
        </dl>
        <details>
          <summary>Changing these, and logging in with a passkey</summary>
          <p>Security keys (<code>ed25519-sk</code>) are the SSH form of passkeys: the private key never leaves the device, and each login needs a touch. Make one with <code>ssh-keygen -t ed25519-sk</code>.</p>
          {#if !ssh.totp}<p>One-time codes need <code>libpam-google-authenticator</code> in sshd's PAM settings. Each person then runs <code>google-authenticator</code> themselves, so the secret never passes through the panel.</p>{/if}
          <p>Who may log in, and from where, is <code>SSH_ALLOW</code> in host.env, applied with <code>sudo cirrusux-setup apply ssh</code>.</p>
        </details>
      {/if}
    </Card>

    {#each shown as u (u.name)}<AccountCard user={u} {ssh} {panelKey} />{/each}
    {#if others.length}
      <p class="c-note"><Info />Accounts with no login shell can't use SSH: {others.slice(0, 12).map((u) => u.name).join(', ')}{others.length > 12 ? ` and ${others.length - 12} more` : ''}.</p>
    {/if}

    {#if mode.onePerson}
      <p class="c-note"><Info /><span>CirrusUX is for one person, so the panel makes no new accounts. If you need one, run <code>sudo adduser NAME</code> on {mode.server}. Those the panel made can still be removed here, and their files are kept.</span></p>
    {:else}
    <Card title="Add an account" subtitle="A new person who can log in over SSH and SFTP. It starts with no password and no key, so nobody can log in until you add a key. A removed account's name gets its old home folder and keys back.">
      <form class="c-stack" onsubmit={(e) => { e.preventDefault(); create(); }}>
        <div class="new">
          <label class="c-field">Login name
            <input class="c-input mono" bind:value={newName} placeholder="sam" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="32" />
          </label>
          <fieldset>
            <legend class="sr-only">What it can do</legend>
            <label><input type="radio" bind:group={newRole} value="user" />Log in and use their own files</label>
            <label><input type="radio" bind:group={newRole} value="admin" />Also run commands as root</label>
          </fieldset>
        </div>
        {#if newName && !nameOk}<p class="c-warn c-small">Use lowercase letters, digits, - and _, starting with a letter, and a name that isn't taken.</p>{/if}
        {#if newRole === 'admin'}<p class="muted c-small">An administrator also needs a password before <code>sudo</code> works. Set one on the server with <code>sudo passwd {newName || 'NAME'}</code>.</p>{/if}
        <div><Button type="submit" variant="primary" disabled={!nameOk || asleep || !agentCan('account_create')} title={needsAgent('account_create')}>Create account…</Button></div>
      </form>
      <p class="faint c-small">Accounts made here can be removed here, and their files are kept. Others are removed on the server with <code>deluser</code>.</p>
    </Card>
    {/if}
    {#if acc.errors?.length}<p class="c-note c-warn"><Info />Couldn't read: {acc.errors.join('; ')}</p>{/if}
  {/if}
</div>

<style>
  .ways { margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 18px; }
  .ways div { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .ways dt { font-size: 0.767rem; font-weight: 600; letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-faint); }
  .ways dd { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
  summary { cursor: pointer; color: var(--text-muted); font-size: 0.867rem; }
  details p { margin-top: 8px; font-size: 0.867rem; color: var(--text-muted); max-width: 75ch; }
  .new { display: grid; grid-template-columns: minmax(0, 340px) minmax(0, 1fr); gap: 20px; align-items: end; }
  fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  fieldset label { display: flex; align-items: center; gap: 10px; min-height: 24px; cursor: pointer; }
  input[type='radio'] { width: 17px; height: 17px; margin: 0; accent-color: var(--accent); }
  @media (max-width: 639px) { .new { grid-template-columns: minmax(0, 1fr); } }
</style>
