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

<Card title="Commands" subtitle="Apps with full access can do whatever this account can on {mode.server}.">
  {#if !connect.terminal}
    <p class="c-note"><TriangleAlert /><span>Commands need the panel's Terminal, which is off. Set <code>CIRRUS_TERMINAL=on</code> on the gateway to use them.</span></p>
  {:else}
    <div class="c-row">
      <label class="c-field">Run as<select class="c-input" value={connect.account} onchange={(e) => void pick(e.currentTarget.value)}>
        <option value="">No commands</option>
        {#each names as n (n)}<option value={n}>{n}</option>{/each}
      </select></label>
      {#if connect.account}<Button onclick={check} disabled={checking}>{checking ? 'Trying…' : 'Try it'}</Button>{/if}
    </div>
    <div aria-live="polite">
      {#if result?.ok}
        <p class="c-note"><CircleCheck /><span>Commands run as {connect.account}.</span></p>
      {:else if result}
        <p class="c-note"><TriangleAlert /><span>It didn't work: {result.error}.</span></p>
        <div class="c-row"><Button size="sm" onclick={() => go('accounts')}>Accounts</Button><Button size="sm" onclick={() => go('terminal')}>Terminal</Button></div>
      {/if}
    </div>
    {#if admin}<p class="c-note"><TriangleAlert /><span>{connect.account} is an administrator, so apps may be able to use sudo. A separate, limited account is safer.</span></p>{/if}
    <p class="c-small muted">First allow the Terminal for this account on the Accounts page, then open the Terminal as it once.</p>
  {/if}
</Card>
