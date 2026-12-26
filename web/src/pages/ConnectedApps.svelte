<script lang="ts">
  // Desktop apps whose language models use this server over MCP
  // (docs/MCP.md). Owners only, and off until an owner switches it on.
  import PageHead from '../lib/components/PageHead.svelte';
  import Card from '../lib/components/Card.svelte';
  import Button from '../lib/components/Button.svelte';
  import CodeLine from '../lib/components/CodeLine.svelte';
  import AppList from '../lib/connect/AppList.svelte';
  import CommandAccount from '../lib/connect/CommandAccount.svelte';
  import { SETUPS } from '../lib/connect/setup';
  import { connect, loadConnect, setOn } from '../lib/state/connect.svelte';
  import { ask } from '../lib/state/ui.svelte';
  import { isOwner, mode } from '../lib/api.svelte';
  import { Lock, TriangleAlert } from '../lib/icons';

  let picked = $state(SETUPS[0].id);
  const setup = $derived(SETUPS.find((s) => s.id === picked) ?? SETUPS[0]);

  $effect(() => {
    if (isOwner()) void loadConnect();
  });

  const n = $derived(connect.apps.filter((a) => !a.ended).length);
  const heading = $derived(
    !connect.loaded ? 'Connected apps' : !connect.on ? 'No app can connect' : !n ? 'Ready for your first app' : n === 1 ? 'One app is connected' : `${n} apps are connected`,
  );

  function off() {
    ask({
      title: 'Stop every app from connecting?',
      body: 'They are all refused at once, and commands they have running are stopped. The list is kept, so they work again when you switch this back on.',
      command: 'switch connected apps off',
      confirmLabel: 'Switch it off',
      danger: true,
      changelog: 'Stopped apps connecting to the panel',
      run: () => void setOn(false),
    });
  }
</script>

<div class="c-page">
  <PageHead title={heading} lede="Use {mode.server} from the AI app on your own computer. The model can be one that runs there, as in LM Studio, or a hosted one, as in Claude. You let each app in yourself, and choose what it may do.">
    {#snippet actions()}{#if connect.loaded && connect.on}<Button variant="danger" onclick={off}>Switch it off…</Button>{/if}{/snippet}
  </PageHead>

  {#if !isOwner()}
    <Card><p class="c-note"><Lock /><span>Only the owner of this panel connects apps.</span></p></Card>
  {:else if connect.loaded && !connect.on}
    <Card title="Let apps connect" subtitle="It uses MCP, the way most AI apps reach outside tools. Nothing can connect until you switch it on, and even then each app has to be let in by you.">
      <p class="c-note"><TriangleAlert /><span>An app with a hosted model sends what it reads here to that company. Passwords and keys that are recognised are masked, but names, logs and file contents are not.</span></p>
      <div><Button variant="primary" onclick={() => void setOn(true)}>Switch it on</Button></div>
    </Card>
  {:else if connect.loaded}
    <Card title="Set up an app" subtitle="The app has to be able to open this address itself, so its computer must be on your network or your tailnet.">
      {#if connect.selfSigned}<p class="c-note"><TriangleAlert /><span>You have the panel open at its local address, whose certificate it made itself. Most apps refuse that. Open the panel at its Tailscale or reverse proxy address to get one that works.</span></p>{/if}
      <CodeLine text={connect.url} label="Copy the address" />
      <label class="c-field app">The app<select class="c-input" bind:value={picked}>{#each SETUPS as s (s.id)}<option value={s.id}>{s.label}</option>{/each}</select></label>
      <p class="muted">{setup.steps}</p>
      {#if setup.id !== 'address'}<CodeLine text={setup.text(connect.url)} label="Copy the settings" wrap />{/if}
    </Card>
    <AppList />
    <CommandAccount />
  {/if}
</div>

<style>
  .app { max-width: 20rem; }
</style>
