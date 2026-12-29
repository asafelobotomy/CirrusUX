<script lang="ts">
  import Card from '../components/Card.svelte';
  import Badge from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import { confirmAddKey, confirmLock, confirmRemoveAccount, confirmRemoveKey } from '../state/actions';
  import { agentCan, live, needsAgent } from '../state/live.svelte';
  import { power } from '../state/power.svelte';
  import { mode } from '../api.svelte';
  import { keyProblem, lastKeyRefusal, lockRefusal, loginMethods, sshAllowed, type Account, type SSHInfo } from '../access';
  import { KeyRound, Lock, Plus, SquareTerminal, Trash2 } from '../icons';

  let { user, ssh, panelKey = '' }: { user: Account; ssh: SSHInfo; panelKey?: string } = $props();

  let adding = $state(false);
  let pasted = $state('');
  const problem = $derived(pasted ? keyProblem(pasted) : null);
  const asleep = $derived(mode.live && power.state !== 'awake');
  const methods = $derived(loginMethods(ssh, user));
  const panelKeyAdded = $derived(user.keys.some((k) => isPanel(k.public)));
  const editable = $derived(user.uid >= 1000 && user.canLogin);
  // What the server would refuse is refused here first, with the reason.
  const noLock = $derived(live.access ? lockRefusal(live.access, user) : undefined);
  const noRemove = $derived(lastKeyRefusal(ssh, user));
  const forced = $derived(user.keys.filter((k) => k.forced).length);

  const sentence = $derived(
    user.locked ? "Locked: no login works."
      : methods.length ? `Logs in with ${methods.join(' and ')}.`
        : forced && forced === user.keys.length ? `No SSH login: its ${forced === 1 ? 'key only runs' : 'keys only run'} a set command.`
        : user.uid === 0 ? `No SSH login. Root logins are ${ssh.rootLogin === 'no' ? 'off' : ssh.rootLogin === 'yes' ? 'on, but no key or password is set' : 'keys only, and none is added'}.`
          : 'No SSH login yet. Add a key.',
  );
  const isPanel = (pub: string) => !!panelKey && pub === panelKey.split(/\s+/).slice(0, 2).join(' ');

  function add() {
    if (problem) return;
    confirmAddKey(user.name, pasted);
    pasted = '';
    adding = false;
  }
</script>

<Card>
  <div class="head">
    <span class="face" aria-hidden="true">{user.name[0]}</span>
    <div class="who">
      <h2><code>{user.name}</code>
        {#if user.admin || user.uid === 0}<Badge tone="accent">Administrator</Badge>{/if}
        {#if user.locked}<Badge tone="warn">{#snippet icon()}<Lock size={12} />{/snippet}Locked</Badge>
        {:else if !user.canLogin}<Badge>No login shell</Badge>
        {:else if sshAllowed(ssh, user)}<Badge tone="ok">SSH allowed</Badge>
        {:else}<Badge>SSH not allowed</Badge>{/if}
      </h2>
      <p>{sentence}</p>
      <p class="home"><code>{user.home}</code> · <code>{user.shell}</code></p>
    </div>
    {#if editable && user.locked && user.lockedByPanel}
      <Button size="sm" disabled={asleep || !agentCan('account_unlock')} title={needsAgent('account_unlock')} onclick={() => confirmLock(user.name, false)}>Unlock…</Button>
    {/if}
  </div>

  {#if user.keysError}
    <p class="faint c-small">Keys not shown: {user.keysError}</p>
  {:else if user.keys.length}
    <ul class="c-list">
      {#each user.keys as k (k.fingerprint)}
        <li>
          <span class="muted key"><KeyRound size={16} /></span>
          <div class="c-item"><span>{k.comment || 'A key with no name'}</span><span><code class="fp">{k.fingerprint}</code> · {k.type.replace('@openssh.com', '')}</span></div>
          <div class="c-end">
            {#if k.securityKey}<Badge tone="ok">Security key</Badge>{/if}
            {#if k.forced}<Badge>Runs one command only</Badge>{:else if k.options}<Badge tone="warn">Has options</Badge>{/if}
            {#if isPanel(k.public)}<Badge tone="info">This panel's terminal</Badge>{/if}
            {#if editable}
              <Button size="sm" variant="danger" label="Remove…" aria-label={`Remove ${k.comment || k.fingerprint}`} title={needsAgent('ssh_key_remove') ?? noRemove}
                disabled={asleep || !agentCan('ssh_key_remove') || !!noRemove} onclick={() => confirmRemoveKey(user.name, k)}>{#snippet icon()}<Trash2 />{/snippet}</Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  {#if editable && adding}
    <div class="c-tight">
      <label class="c-field">Public key (.pub file)
        <textarea class="c-input mono" bind:value={pasted} rows="3" spellcheck="false" placeholder="ssh-ed25519 AAAA… you@laptop"></textarea>
      </label>
      {#if problem}<p class="c-warn c-small">{problem}</p>{/if}
      <div class="c-row">
        <Button size="sm" variant="primary" disabled={!pasted || !!problem} onclick={add}>Add key…</Button>
        <Button size="sm" variant="ghost" onclick={() => { adding = false; pasted = ''; }}>Cancel</Button>
      </div>
    </div>
  {/if}
  {#if editable && user.locked && !user.lockedByPanel}
    <p class="faint c-small">It expired on a date set on the server (<code>chage -E</code>), so unlock it there.</p>
  {/if}
  {#if editable && (!user.locked || user.createdByPanel)}
    <div class="c-between">
      <div class="c-row">
        {#if !adding && !user.locked}
          <Button size="sm" disabled={asleep || !agentCan('ssh_key_add')} title={needsAgent('ssh_key_add')} onclick={() => (adding = true)}>
            {#snippet icon()}<Plus />{/snippet}Add key
          </Button>
        {/if}
        {#if panelKey && !panelKeyAdded && !user.locked}
          <Button size="sm" disabled={asleep || !agentCan('ssh_key_add')} title={needsAgent('ssh_key_add') ?? "Lets this panel's Terminal log in as this account with the gateway's own key"}
            onclick={() => confirmAddKey(user.name, panelKey, { terminal: true })}>
            {#snippet icon()}<SquareTerminal />{/snippet}Allow Terminal…
          </Button>
        {/if}
      </div>
      <div class="c-row">
        {#if user.createdByPanel}
          <Button size="sm" variant="ghost" title={needsAgent('account_remove') ?? 'Keeps the home folder and its files'} disabled={asleep || !agentCan('account_remove')} onclick={() => confirmRemoveAccount(user.name)}>Remove…</Button>
        {/if}
        {#if !user.locked}
          <Button size="sm" variant="danger" disabled={asleep || !agentCan('account_lock') || !!noLock} title={needsAgent('account_lock') ?? noLock} onclick={() => confirmLock(user.name, true)}>Lock…</Button>
        {/if}
      </div>
    </div>
  {/if}
</Card>

<style>
  .head { display: flex; gap: 14px; align-items: center; flex-wrap: wrap; }
  .face { flex: none; display: grid; place-items: center; width: 38px; height: 38px; border-radius: 50%; background: var(--surface-3); font-weight: 600; }
  .who { flex: 1 1 200px; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  h2 { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 1.067rem; font-weight: 600; }
  .who p { font-size: 0.9rem; color: var(--text-muted); }
  .who .home { font-size: 0.8rem; color: var(--text-faint); overflow-wrap: anywhere; }
  .key { display: inline-flex; }
  .fp { font-size: 0.92em; }
  textarea { resize: vertical; }
</style>
