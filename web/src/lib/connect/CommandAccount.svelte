<script lang="ts">
  // The one account that connected apps' commands run as.
  import Card from '../components/Card.svelte';
  import Button from '../components/Button.svelte';
  import { checkAccount, connect, setAccount } from '../state/connect.svelte';
  import { live } from '../state/live.svelte';
  import { mode } from '../api.svelte';
  import { people } from '../access';
  import { go } from '../state/ui.svelte';
  import { CircleCheck, TriangleAlert } from '../icons';

  let checking = $state(false);
  let result = $state<{ ok: boolean; error?: string } | null>(null);

  const accounts = $derived(people(live.access));
  const names = $derived([...new Set([...accounts.map((a) => a.name), ...(connect.account ? [connect.account] : [])])]);
  const admin = $derived(!!accounts.find((a) => a.name === connect.account)?.admin);

  async function check() {
    checking = true;
    result = await checkAccount();
    checking = false;
  }
  async function pick(name: string) {
    result = null;
    if ((await setAccount(name)) && name) await check();
  }
</script>

<Card title="Commands" subtitle="An app that may do anything can also run commands on {mode.server}, as the account you pick here. It can do whatever that account can.">
  {#if !connect.terminal}
    <p class="c-note"><TriangleAlert /><span>Commands go the way the panel's Terminal does, and that is off. Set <code>CIRRUS_TERMINAL=on</code> on the gateway to use them. Everything else works without it.</span></p>
  {:else}
    <div class="c-row">
      <label class="c-field">They run as<select class="c-input" value={connect.account} onchange={(e) => void pick(e.currentTarget.value)}>
        <option value="">Nobody: no commands</option>
        {#each names as n (n)}<option value={n}>{n}</option>{/each}
      </select></label>
      {#if connect.account}<Button onclick={check} disabled={checking}>{checking ? 'Trying…' : 'Try it'}</Button>{/if}
    </div>
    <div aria-live="polite">
      {#if result?.ok}
        <p class="c-note"><CircleCheck /><span>Works: a command ran as {connect.account}.</span></p>
      {:else if result}
        <p class="c-note"><TriangleAlert /><span>It didn't work: {result.error}.</span></p>
        <div class="c-row"><Button size="sm" onclick={() => go('accounts')}>Accounts</Button><Button size="sm" onclick={() => go('terminal')}>Terminal</Button></div>
      {/if}
    </div>
    {#if admin}<p class="c-note"><TriangleAlert /><span>{connect.account} is an administrator. If it can use sudo without a password, so can a connected app. A separate account with only what it needs is safer.</span></p>{/if}
    <p class="c-small muted">The account has to accept the panel's key (on the Accounts page), and you need to have opened the Terminal as it once, so the server's own key is checked.</p>
  {/if}
</Card>
