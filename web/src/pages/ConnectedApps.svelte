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
    !connect.loaded ? 'Connected apps' : !connect.on ? 'Connected apps are off' : !n ? 'Ready for your first app' : n === 1 ? '1 app connected' : `${n} apps connected`,
  );

  function on() {
    ask({
      title: 'Let apps connect?',
      body: `Apps can then ask to use ${mode.server}. None gets in until you approve it and choose what it may do.`,
      command: 'switch connected apps on',
      undoNote: 'Switch it off here at any time.',
      confirmLabel: 'Switch on',
      changelog: 'Let apps connect to the panel',
      run: () => void setOn(true),
    });
  }

  function off() {
    ask({
      title: 'Switch connected apps off?',
      body: 'Every app is cut off now, and commands they are running stop. The list is kept for when you switch this back on.',
      command: 'switch connected apps off',
      confirmLabel: 'Switch off',
      danger: true,
      changelog: 'Stopped apps connecting to the panel',
      run: () => void setOn(false),
    });
  }
</script>

<div class="c-page">
  <PageHead title={heading} lede="Use {mode.server} from an AI app on your computer, such as Claude or LM Studio.">
    {#snippet actions()}{#if connect.loaded && connect.on}<Button variant="danger" onclick={off}>Switch off…</Button>{/if}{/snippet}
  </PageHead>

  {#if !isOwner()}
    <Card><p class="c-note"><Lock /><span>Only the panel's owner can connect apps.</span></p></Card>
  {:else if connect.loaded && !connect.on}
    <Card title="Let apps connect" subtitle="You approve each app, and choose what it may do." info="Apps connect over MCP, the way most AI apps reach outside tools.">
      <p class="c-note"><TriangleAlert /><span>An app with a hosted model sends what it reads here to that company. Recognised passwords and keys are masked. Names, logs and files are not.</span></p>
      <div><Button variant="primary" onclick={on}>Switch on…</Button></div>
    </Card>
  {:else if connect.loaded}
    <Card title="Set up an app" subtitle="Its computer must be on your network or tailnet.">
      {#if connect.selfSigned}<p class="c-note"><TriangleAlert /><span>Most apps refuse this local address, because its certificate is self-made. Open the panel at its Tailscale or proxy address and copy that one. Without one, give this address a certificate your computer trusts: docs/MCP.md says how.</span></p>{/if}
      <CodeLine text={connect.url} label="Copy address" />
      <label class="c-field app">App<select class="c-input" bind:value={picked}>{#each SETUPS as s (s.id)}<option value={s.id}>{s.label}</option>{/each}</select></label>
      <p class="muted">{setup.steps}</p>
      {#if setup.id !== 'address'}<CodeLine text={setup.text(connect.url)} label="Copy settings" wrap />{/if}
    </Card>
    <AppList />
    <CommandAccount />
  {/if}
</div>

<style>
  .app { max-width: 20rem; }
</style>
